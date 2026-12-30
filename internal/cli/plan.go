package cli

import (
	"encoding/json"
	"fmt"
	"os"
	"sort"

	"github.com/Novirmor/homonto/internal/adapter"
	"github.com/Novirmor/homonto/internal/plan"
	"github.com/Novirmor/homonto/internal/projection"
	"github.com/spf13/cobra"
)

func planCmd() *cobra.Command {
	var (
		output   string
		exitFlag bool
	)
	cmd := &cobra.Command{
		Use:   "plan",
		Short: "Show what apply would change",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if output != "text" && output != "json" {
				return fmt.Errorf("plan: --output %q is not one of text|json", output)
			}
			cfgPath, _ := cmd.Flags().GetString("config")
			home, _ := os.UserHomeDir()
			e, err := projection.Build(cmd.Context(), cfgPath, home, "homonto")
			if err != nil {
				return err
			}
			e.HomontoVersion = Version
			sets, err := e.Plan()
			if err != nil {
				return err
			}
			// A digest-only remote repin is invisible to the symlink plan but
			// still a pending change; surface it here too (F6).
			repins, err := e.PendingRemoteRepins()
			if err != nil {
				return err
			}
			// Compare generated catalog files even when their projected links
			// stay put or other projection changes are already visible.
			catalog, err := e.PreviewCatalog()
			if err != nil {
				return err
			}
			if exitFlag {
				setExitCode(planExitCode(plan.HasChanges(sets), len(repins), catalog.Pending))
			}
			if output == "json" {
				return planJSON(cmd, sets, repins, catalog, append(e.IntegrationWarnings(), e.Warnings...), e.Cfg.RepoDirs())
			}
			for _, w := range append(e.IntegrationWarnings(), e.Warnings...) {
				cmd.Println("warn:", w)
			}
			// Declared [repos] context (ADR 0024 stage 2): the plan names every
			// repository the config spans. Repo-tagged project resources then
			// render in their own opencode@<repo> changeset, making every
			// cross-repo effect visible before apply.
			for _, line := range renderRepos(e.Cfg.RepoDirs()) {
				cmd.Println(line)
			}
			if !plan.HasChanges(sets) && len(repins) == 0 {
				if err := coverageComplete(e.Warnings); err != nil {
					return err
				}
				if catalog.Pending {
					cmd.Println("No projection changes; catalog re-materialization pending (run `homonto apply`).")
				} else {
					cmd.Println("No changes. Everything up to date.")
				}
			} else {
				cmd.Print(plan.Render(sets))
				if len(repins) > 0 {
					cmd.Print(renderRepins(repins))
				}
				if catalog.Pending {
					cmd.Println("Catalog re-materialization pending (run `homonto apply`).")
				}
			}
			if len(catalog.Subagents) > 0 {
				cmd.Println("Rendered subagents:")
				for _, change := range catalog.Subagents {
					cmd.Printf("  %s %s\n", change.Action, change.Path)
					for _, line := range change.Detail {
						cmd.Printf("    %s\n", line)
					}
				}
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&output, "output", "text", "output format: text or json")
	cmd.Flags().BoolVar(&exitFlag, "exit-code", false, "exit 2 when changes are pending (opt-in taxonomy)")
	return cmd
}

// planJSON emits the plan as a conservative machine-readable object: per-tool
// visible changes as {action, key} only (never Old/New, which can carry
// unresolved secret tokens), pending remote repins by name, declared repos by
// name and resolved path, pending catalog file actions, and warnings.
func planJSON(cmd *cobra.Command, sets []adapter.ChangeSet, repins []projection.RemoteRepin, catalog projection.CatalogPreview, warnings []string, repos map[string]string) error {
	type changeJSON struct {
		Action string `json:"action"`
		Key    string `json:"key"`
	}
	type setJSON struct {
		Tool    string       `json:"tool"`
		Changes []changeJSON `json:"changes"`
	}
	setsOut := []setJSON{}
	for _, s := range sets {
		var cs []changeJSON
		for _, c := range s.Changes {
			if c.Action == "noop" {
				continue
			}
			cs = append(cs, changeJSON{Action: string(c.Action), Key: c.Key})
		}
		if len(cs) > 0 {
			setsOut = append(setsOut, setJSON{Tool: s.Tool, Changes: cs})
		}
	}
	repinsOut := []struct {
		Name string `json:"name"`
	}{}
	for _, r := range repins {
		repinsOut = append(repinsOut, struct {
			Name string `json:"name"`
		}{Name: r.Name})
	}
	reposOut := []struct {
		Name string `json:"name"`
		Path string `json:"path"`
	}{}
	for _, name := range sortedRepoNames(repos) {
		reposOut = append(reposOut, struct {
			Name string `json:"name"`
			Path string `json:"path"`
		}{Name: name, Path: repos[name]})
	}
	if warnings == nil {
		warnings = []string{}
	}
	b, err := json.MarshalIndent(struct {
		Changes []setJSON `json:"changes"`
		Repins  []struct {
			Name string `json:"name"`
		} `json:"repins"`
		Repos []struct {
			Name string `json:"name"`
			Path string `json:"path"`
		} `json:"repos"`
		Warnings []string                  `json:"warnings"`
		Catalog  projection.CatalogPreview `json:"catalog"`
	}{Changes: setsOut, Repins: repinsOut, Repos: reposOut, Warnings: warnings, Catalog: catalog}, "", "  ")
	if err != nil {
		return err
	}
	cmd.Println(string(b))
	return nil
}

// renderRepos prints the declared-repos context block (ADR 0024 stage 2):
// every repository the config spans, by name and resolved path, and the rule
// that repo-tagged project resources project only into their named repository.
func renderRepos(repos map[string]string) []string {
	if len(repos) == 0 {
		return nil
	}
	out := []string{"repos (repo-tagged project resources project only into their named repo):"}
	for _, name := range sortedRepoNames(repos) {
		out = append(out, fmt.Sprintf("  %s  %s", name, repos[name]))
	}
	return out
}

func sortedRepoNames(repos map[string]string) []string {
	names := make([]string, 0, len(repos))
	for name := range repos {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}
