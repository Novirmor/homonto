package config

import (
	"fmt"
	"slices"
	"strings"
	"unicode"

	"github.com/Novirmor/homonto/internal/agentfm"
)

func variantToken(label, variant string) error {
	if variant == "" {
		return fmt.Errorf("parse config: %s variant must not be empty", label)
	}
	for _, r := range variant {
		if !(unicode.IsLetter(r) || unicode.IsDigit(r) || r == '.' || r == '_' || r == '-') {
			return fmt.Errorf("parse config: %s variant %q is invalid; use a plain variant name (e.g. \"high\", \"xhigh\")", label, variant)
		}
	}
	if strings.TrimSpace(variant) != variant {
		return fmt.Errorf("parse config: %s variant %q is invalid; use a plain variant name (e.g. \"high\", \"xhigh\")", label, variant)
	}
	return nil
}

// validateModelSpec checks one model/variant/effort triple against what `tool`
// can actually express. Only require a model after merging partial overrides.
func validateModelSpec(tool, label string, r ModelRoute, resolved bool) error {
	if strings.ContainsFunc(r.Model, func(r rune) bool { return unicode.IsControl(r) || r == '\u2028' || r == '\u2029' }) {
		return fmt.Errorf("parse config: %s model must not contain controls or line breaks", label)
	}
	if r.Steps != nil && *r.Steps <= 0 {
		return fmt.Errorf("parse config: %s steps must be positive", label)
	}
	model := strings.TrimSpace(r.Model)
	variant := strings.TrimSpace(r.Variant)
	effort := strings.TrimSpace(r.Effort)
	if resolved && model == "" && (tool == HarnessOpenCode || tool == HarnessAntigravity && effort != "") {
		return fmt.Errorf("parse config: %s model is required", label)
	}
	switch tool {
	case "opencode":
		if strings.Contains(model, "#") {
			return fmt.Errorf("parse config: %s model %q must not include a #variant suffix; declare variant separately", label, model)
		}
		if effort != "" {
			return fmt.Errorf("parse config: %s sets effort %q, but OpenCode has no effort setting — select variants (medium, high, xhigh, …) with variant", label, effort)
		}
		if variant != "" {
			if err := variantToken(label, variant); err != nil {
				return err
			}
		}
		for _, add := range r.BashAllowAdd {
			if err := bashAllowAddToken(label, add); err != nil {
				return err
			}
		}
	case HarnessClaude:
		if variant != "" {
			return fmt.Errorf("parse config: %s sets variant %q; Claude Code selects reasoning effort with effort (low, medium, high, xhigh, max)", label, variant)
		}
		switch effort {
		case "", "low", "medium", "high", "xhigh", "max":
		default:
			return fmt.Errorf("parse config: %s effort %q is not a Claude Code effort level (low, medium, high, xhigh, max)", label, effort)
		}
		if strings.ContainsAny(model, "/ \t#") {
			return fmt.Errorf("parse config: %s model %q must be a Claude Code alias (sonnet, opus, haiku, inherit) or a model id such as claude-sonnet-5-5", label, model)
		}
		for _, add := range r.BashAllowAdd {
			if err := bashAllowAddToken(label, add); err != nil {
				return err
			}
		}
	case HarnessAntigravity:
		if variant != "" {
			return fmt.Errorf("parse config: %s sets variant %q; Antigravity does not use variants", label, variant)
		}
		if _, err := agentfm.AntigravityDispatchModel(model, effort); err != nil {
			return fmt.Errorf("parse config: %s: %w", label, err)
		}
		for _, add := range r.BashAllowAdd {
			if err := bashAllowAddToken(label, add); err != nil {
				return err
			}
		}
	case HarnessGeneric:
		if variant != "" {
			return fmt.Errorf("parse config: %s sets variant %q; generic harness does not use variants (use effort)", label, variant)
		}
		switch effort {
		case "", "low", "medium", "high", "xhigh":
		default:
			return fmt.Errorf("parse config: %s effort %q is not a supported effort level (low, medium, high, xhigh)", label, effort)
		}
		for _, add := range r.BashAllowAdd {
			if err := bashAllowAddToken(label, add); err != nil {
				return err
			}
		}
	}
	return nil
}

// bashAllowAddToken rejects an additive bash_allow command that cannot be an
// exact, safe allow (ADR 0029): OpenCode pattern metacharacters would
// silently generalize the rule, shell composition would smuggle logic past
// the allowlist, and command-bearing lines can carry credentials.
func bashAllowAddToken(label, add string) error {
	cmd := strings.TrimSpace(add)
	if cmd == "" {
		return fmt.Errorf("parse config: %s bash_allow_add entries must be non-empty", label)
	}
	if strings.ContainsAny(cmd, "*?[]{}") {
		return fmt.Errorf("parse config: %s bash_allow_add %q must be an exact command; wildcards belong in the agent's base bash_allow, not in an addition", label, cmd)
	}
	for _, bad := range []string{"|", "&&", "||", ";", ">", "<", "$(", "`", "\\\n"} {
		if strings.Contains(cmd, bad) {
			return fmt.Errorf("parse config: %s bash_allow_add %q carries shell composition; only a single exact command is allowed", label, cmd)
		}
	}
	if strings.ContainsAny(cmd, "=") || strings.Contains(cmd, "PASS") || strings.Contains(cmd, "TOKEN") || strings.Contains(cmd, "KEY") || strings.Contains(cmd, "SECRET") {
		return fmt.Errorf("parse config: %s bash_allow_add %q looks like an environment assignment or carries a credential-like name; refusing", label, cmd)
	}
	fields := strings.Fields(cmd)
	executable := fields[0]
	if slash := strings.LastIndex(executable, "/"); slash >= 0 {
		executable = executable[slash+1:]
	}
	if executable == "env" || executable == "command" || executable == "nice" || executable == "timeout" || executable == "xargs" || executable == "rm" || executable == "sudo" || executable == "su" || executable == "sh" || executable == "bash" || executable == "zsh" || executable == "fish" || executable == "curl" || strings.HasPrefix(executable, "mkfs") || strings.HasPrefix(executable, "dd") {
		return fmt.Errorf("parse config: %s bash_allow_add %q is a wrapper, destructive, privilege-escalating, shell, or network-fetching command; refusing", label, cmd)
	}
	return nil
}

// ValidateBashAllowAdd applies the same additive-allow rules used while loading
// configuration. Callers that produce suggestions must not offer snippets the
// loader will reject.
func ValidateBashAllowAdd(add string) error {
	return bashAllowAddToken("bash_allow_add", add)
}

// validateModels ensures every declared subagent resolves an explicit per-tool
// model for every tool it is enabled for, and that every model/variant/effort
// value is one the target tool can actually express. An OpenCode subagent that
// lacks a model after engine role defaults and fallbacks fails loading, rather
// than rendering with no model line.
//
// The must-declare check applies only to builtin: subagents: local:/remote:
// content is projected verbatim (never rendered through agentfm), so an
// override on those sources could never apply and is rejected separately by
// validateSubagentOverrides. The per-subagent override walk also runs here so
// both checks report a deterministic offender.
//
// The check covers BOTH explicit [subagents.<name>] declarations and the
// builtin subagents a framework expands. The explicit walk below iterates
// c.Subagents by config key; the framework-expanded walk iterates
// ExpandedSubagentEntriesForTool and resolves each expanded builtin's model
// the same way rendering does (catalog name → c.Subagents[<catalog-name>]
// override block). Without the second walk a config that installs a framework
// but omits the per-tool model blocks for its expanded agents would load
// clean and render agents with no model line — the silent default R1 forbids.
func validateModels(c *Config) error {
	if err := validateRetiredModels(c); err != nil {
		return err
	}
	names := sortedKeys(c.Subagents)
	for _, tool := range c.EnabledModelTools() {
		if err := validateToolModels(c, tool, names); err != nil {
			return err
		}
	}
	return validateSubagentOverrides(c)
}

func validateRetiredModels(c *Config) error {
	// Retired onto/to primary model blocks (ADR 0045) are detected FIRST: a
	// real pre-v0.21 config carries exactly that shape and no homonto block,
	// so the required-model walk below would otherwise fail with a bare
	// "model is required" before the rename guidance could surface.
	for _, name := range []string{"onto", "to"} {
		if sa, ok := c.Subagents[name]; ok && sa.IsTuneOnly() && sa.OpenCode.IsSet() {
			return fmt.Errorf("parse config: subagents.%s.opencode names the retired %s primary — rename the model block to [subagents.homonto.opencode] (ADR 0045)", name, name)
		}
	}
	for _, workflow := range c.Workflows {
		sa := c.Subagents["h-spike"]
		if workflow.Source != "builtin:h" || !sa.IsTuneOnly() {
			continue
		}
		// A custom package can still provide its own h-spike alongside h.
		cl, err := c.PackageCatalog()
		if err != nil {
			return err
		}
		if _, provided := cl.SubagentPath("h-spike"); provided || c.unresolvedRemoteExperts() {
			break
		}
		for _, tool := range harnessIDs {
			if sa.ModelOverrideFor(tool).IsSet() {
				return fmt.Errorf("parse config: builtin:h retired h-spike — rename [subagents.h-spike.%s] to [subagents.h-analyst.%s] and keep its settings", tool, tool)
			}
		}
	}
	return nil
}

func validateToolModels(c *Config, tool string, names []string) error {
	// Validate explicit builtins before expansion; local and remote content
	// is installed verbatim. Tune-only entries are not declarations.
	declared := map[string]bool{}
	var explicit []string
	for _, name := range names {
		sa := c.Subagents[name]
		cat, builtin := SubagentCatalogName(sa.Source)
		if !builtin || !slices.Contains(sa.TargetsOrAll(), tool) {
			continue
		}
		declared[cat] = true
		explicit = append(explicit, name)
	}
	explicitRoutes := c.SubagentOverridesFor(tool, declared)
	for _, name := range explicit {
		cat, _ := SubagentCatalogName(c.Subagents[name].Source)
		if err := validateModelSpec(tool, "subagents."+name+"."+tool, explicitRoutes[cat], true); err != nil {
			return err
		}
	}

	// Doctor must still be able to report a stale or unavailable package.
	expanded, err := c.ExpandedSubagentEntriesForTool(tool)
	if err != nil {
		return nil
	}
	installed, err := installedBuiltinNames(expanded)
	if err != nil {
		return err
	}
	routes := c.SubagentOverridesFor(tool, installed)
	for _, entry := range expanded {
		cat, builtin := SubagentCatalogName(entry.Resource.Source)
		if !builtin || declared[cat] {
			continue
		}
		if err := validateModelSpec(tool, "subagents."+cat+"."+tool, routes[cat], true); err != nil {
			return err
		}
	}
	return nil
}

// Model routes are keyed by catalog identity, not the installed alias.
func installedBuiltinNames(expanded []NamedResource) (map[string]bool, error) {
	aliases := map[string]string{}
	installed := map[string]bool{}
	for _, entry := range expanded {
		cat, ok := SubagentCatalogName(entry.Resource.Source)
		if !ok {
			continue
		}
		if previous, exists := aliases[cat]; exists && previous != entry.Name {
			return nil, fmt.Errorf("parse config: subagents.%s and subagents.%s install builtin:%s under different aliases; one builtin renders one host name, so install it under only one name", previous, entry.Name, cat)
		}
		aliases[cat] = entry.Name
		installed[cat] = true
	}
	return installed, nil
}

// rejectLegacyModels fails naming the first [models.<tool>.<level>] block the
// TOML decoder picked up. pelletier/go-toml/v2 populates the Config's Models
// detector field, so any non-empty value triggers this rejection; without it,
// a config edited for the removed tier system would parse clean and silently
// lose its model declarations. The offender is walked in sorted order for a
// deterministic error.
func rejectLegacyModels(m modelsTable) error {
	for _, tool := range []struct {
		name   string
		routes map[string]ModelRoute
	}{
		{"claude", m.Claude},
		{"opencode", m.OpenCode},
	} {
		if len(tool.routes) == 0 {
			continue
		}
		levels := sortedKeys(tool.routes)
		return fmt.Errorf("parse config: models.%s.%s is an unknown table — model tiers were removed; declare per-agent models via [subagents.<name>.%s]", tool.name, levels[0], tool.name)
	}
	return nil
}

// validateSubagentOverrides checks every [subagents.<name>.<tool>] block —
// deliberately IGNORING the entry's targets, because the engine applies
// overrides unconditionally when it renders both tools' variants. The previous
// version iterated TargetsOrAll(), which let an untargeted tool's block skip
// validation entirely and stamp any value straight into a live agent file.
//
// It also rejects the two silent-no-op classes the review found: an override on
// a local:/remote: source (that content is never rendered, so the override can
// never apply), and a tune-only entry naming an agent that is not installed (a
// typo'd name would otherwise validate, plan, and apply clean while retuning
// nothing).
func validateSubagentOverrides(c *Config) error {
	names := sortedKeys(c.Subagents)

	// The installed builtin agents, by catalog name — what a tune-only entry
	// must resolve against. Computed lazily: only configs that carry overrides
	// pay for the framework expansion.
	var installed map[string]bool
	installedBuiltins := func() (map[string]bool, error) {
		if installed != nil {
			return installed, nil
		}
		installed = map[string]bool{}
		for _, tool := range harnessIDs {
			entries, err := c.ExpandedSubagentEntriesForTool(tool)
			if err != nil {
				return nil, err
			}
			for _, e := range entries {
				if cat, ok := SubagentCatalogName(e.Resource.Source); ok {
					installed[cat] = true
				}
			}
		}
		return installed, nil
	}

	seen := map[string]map[string]struct {
		entry string
		ov    ModelRoute
	}{} // catalog name -> tool -> first override seen
	for _, name := range names {
		sa := c.Subagents[name]
		hasOverride := sa.OpenCode.IsSet() || sa.Claude.IsSet() || sa.Antigravity.IsSet()
		if !hasOverride {
			continue
		}

		// Resolve the catalog name the override applies to. Overrides only make
		// sense for builtin (catalog-rendered) agents: local:/remote: content is
		// projected verbatim, so an override there would be accepted and then
		// silently discarded — reject it instead.
		cat := name
		if !sa.IsTuneOnly() {
			var ok bool
			if cat, ok = SubagentCatalogName(sa.Source); !ok {
				return fmt.Errorf("parse config: subagents.%s declares a model override, but its source %q is not builtin: — local:/remote: agents are projected verbatim and never rendered, so the override could never apply", name, sa.Source)
			}
		} else if !c.unresolvedRemoteExperts() {
			// Remote expert manifests arrive after Load. Build repeats this
			// membership check through ValidateExpertInstallation before planning.
			known, err := installedBuiltins()
			if err != nil {
				return err
			}
			if !known[cat] {
				return fmt.Errorf("parse config: subagents.%s tunes an agent that is not installed — no framework or [subagents.*] declaration provides builtin:%s; if this is a retired onto/to primary, rename the model block to subagents.homonto", name, cat)
			}
		}

		for _, tool := range harnessIDs {
			ov := sa.ModelOverrideFor(tool)
			if !ov.IsSet() {
				continue
			}
			label := "subagents." + name + "." + tool
			// Validate the fragment itself. A variant whose model comes from the
			// override itself can be judged here; an override that names only a
			// variant (with the model coming from elsewhere) is checked at render
			// where the merged spec is known — agentfm.Render errors loudly on an
			// unrenderable combination instead.
			if err := validateModelSpec(tool, label, ov, false); err != nil {
				return err
			}
			// Conflicts are judged per CATALOG name: one builtin renders one
			// file, so two entries' overrides for it must agree or the winner
			// would be map-iteration luck (a different render — and a different
			// materialize fingerprint — every run).
			if seen[cat] == nil {
				seen[cat] = map[string]struct {
					entry string
					ov    ModelRoute
				}{}
			}
			if prev, dup := seen[cat][tool]; dup && !prev.ov.Equal(ov) {
				return fmt.Errorf("parse config: subagents.%s.%s conflicts with subagents.%s.%s — one builtin (%s) renders one file, so its overrides must agree", name, tool, prev.entry, tool, cat)
			}
			seen[cat][tool] = struct {
				entry string
				ov    ModelRoute
			}{name, ov}
		}
	}
	return nil
}

// indexLike reports whether sjson would treat name as an array index:
// all-digit ("0", "42") or "-" followed by digits ("-1", the append form).
func indexLike(name string) bool {
	t := strings.TrimPrefix(name, "-")
	if t == "" {
		return false // "-" alone is a plain key
	}
	for i := 0; i < len(t); i++ {
		if t[i] < '0' || t[i] > '9' {
			return false
		}
	}
	return true
}
