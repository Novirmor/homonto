package tocli

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	toplan "github.com/Novirmor/homonto/internal/engines/to/plan"
	"github.com/Novirmor/homonto/internal/engines/to/state"
	"github.com/Novirmor/homonto/internal/handoff"
	"github.com/Novirmor/homonto/internal/opid"
	"github.com/spf13/cobra"
)

// Excerpt caps: a short plan is carried whole; a long plan is cut to its head
// (the goal) plus every still-unchecked task — the part a resuming session
// actually needs — rather than its first N lines (which, mid-do, are mostly
// finished history).
const (
	planExcerptLines = 60
	planHeadLines    = 20
	planSectionLines = 20
)

// excerptPlan reduces plan.md content to a resume-sized excerpt.
func excerptPlan(content string) string {
	lines := strings.Split(content, "\n")
	if len(lines) <= planExcerptLines {
		return strings.TrimRight(content, "\n")
	}

	contentLines := toplan.Lines(content)
	blocks := toplan.TaskBlocks(contentLines)

	// Do not cut a task contract in half at the head boundary.
	headEnd := planHeadLines
	for _, block := range blocks {
		if block.Start < headEnd && block.End > headEnd {
			headEnd = block.Start
			break
		}
	}
	out := append([]string{}, lines[:headEnd]...)
	out = append(out, "… (plan.md truncated; unchecked tasks below)")
	for _, block := range blocks {
		if block.End <= headEnd || !block.Unchecked {
			continue
		}
		out = append(out, lines[block.Start:block.End]...)
	}
	for i, line := range contentLines {
		if i >= headEnd && strings.HasPrefix(strings.TrimSpace(line), toplan.FinalVerifyLabel) {
			out = append(out, line)
		}
	}
	out = appendPlanSection(out, lines, headEnd, "## Notes")
	out = appendPlanSection(out, lines, headEnd, "## Verification")
	return strings.TrimRight(strings.Join(out, "\n"), "\n")
}

func appendPlanSection(out, lines []string, headEnd int, heading string) []string {
	for start, line := range lines {
		if strings.TrimSpace(line) != heading {
			continue
		}
		end := start + 1
		for end < len(lines) && !strings.HasPrefix(strings.TrimSpace(lines[end]), "## ") {
			end++
		}
		if end <= headEnd {
			return out
		}
		sectionEnd := min(end, start+1+planSectionLines)
		out = append(out, lines[start:sectionEnd]...)
		if sectionEnd < end {
			out = append(out, fmt.Sprintf("… (%s truncated)", heading))
		}
		return out
	}
	return out
}

// handoffCmd builds "to handoff <change-name>": a compact context-recovery
// pack (identity, phase, plan excerpt, the next skill) for continuing
// after a context compaction. Legacy metadata-only recovery stays config-independent;
// versioned scoped changes also validate and report their execution sources.
//
// --json keeps the legacy keys (change/state/plan/next) and adds the
// versioned recovery-envelope fields (ADR 0027) so a machine consumer can
// re-ground without parsing prose. --write persists the metadata-only
// recovery view (JSON + markdown, unique operation-ID filenames).
func handoffCmd() *cobra.Command {
	var (
		dir      string
		jsonMode bool
		doWrite  bool
	)

	cmd := &cobra.Command{
		Use:   "handoff <change-name>",
		Short: "Print a compact recovery pack for a change (read-only)",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runHandoff(cmd, dir, args[0], jsonMode, doWrite)
		},
	}
	cmd.Flags().StringVar(&dir, "dir", ".", "workspace root")
	cmd.Flags().BoolVar(&jsonMode, "json", false, "emit the result as JSON")
	cmd.Flags().BoolVar(&doWrite, "write", false, "persist the metadata-only recovery pack under <workflow-root>/tasks/<name>/.to/handoff/")
	return cmd
}

// nextStep maps a phase and plan progress to the skill that safely continues
// the change. It never recommends the bookkeeping command directly.
func nextStep(name, phase, plan string) string {
	switch phase {
	case tostate.PhasePlan:
		return fmt.Sprintf("continue planning with `/to-plan` for %s", name)
	case tostate.PhaseDo:
		if toplan.HasUncheckedTask(plan) {
			return fmt.Sprintf("resume implementation with `/to-do` for %s", name)
		}
		if findings := toplan.Findings(plan); len(findings) > 0 {
			return fmt.Sprintf("repair the plan with `/to-plan` for %s, keeping phase do: %s", name, findings[0])
		}
		return fmt.Sprintf("verify the outcome and finish with `/to-done` for %s", name)
	case tostate.PhaseDone, tostate.PhaseAbandoned:
		return "terminal state still active; inspect `to doctor` and recover the interrupted archive before checking delivery"
	default:
		return "inspect `to doctor`"
	}
}

func runHandoff(cmd *cobra.Command, root, name string, jsonMode, doWrite bool) error {
	if doWrite {
		unlock, err := lock(root)
		if err != nil {
			return err
		}
		defer unlock()
	}
	st, err := loadChange(root, name)
	if err != nil {
		return err
	}
	var sources map[string]string
	if st.SchemaVersion > 0 {
		_, sources, err = resolvedSources(root, st)
		if err != nil {
			return fmt.Errorf("to handoff: %w", err)
		}
	}

	f, err := openPlan(planPath(root, name))
	if err != nil {
		return fmt.Errorf("to handoff: %w", err)
	}
	defer f.Close()
	b, err := io.ReadAll(f)
	if err != nil {
		return fmt.Errorf("to handoff: reading %s: %w", planPath(root, name), err)
	}
	plan := string(b)
	excerpt := excerptPlan(plan)
	next := nextStep(name, st.Phase, plan)
	progress := toplan.Summarize(plan)
	if st.Phase == tostate.PhaseDo && progress.FirstUncheckedLine > 0 {
		next += fmt.Sprintf("; first open task at plan.md:%d (%d/%d checked); check prerequisites", progress.FirstUncheckedLine, progress.Completed, progress.Total)
	}
	nextArgv := toNextArgv(name, st.Phase, plan)
	control, err := filepath.Abs(root)
	if err != nil {
		return err
	}
	nextArgv = append(nextArgv, "--dir", control)
	sourceNames := make([]string, 0, len(sources))
	for alias := range sources {
		sourceNames = append(sourceNames, alias)
	}
	sort.Strings(sourceNames)
	var sourceContext strings.Builder
	for _, alias := range sourceNames {
		fmt.Fprintf(&sourceContext, "source %q: %s\n", alias, sources[alias])
	}

	if doWrite {
		rec := buildToRecovery(name, st, plan)
		rec.NextArgv = nextArgv
		rec.Artifacts = append(rec.Artifacts, toWorkflowDigests(changeDir(root, name))...)
		jsonBytes, err := json.MarshalIndent(struct {
			handoff.Recovery
			SourceDirs map[string]string `json:"sourceDirs,omitempty"`
		}{rec, sources}, "", "  ")
		if err != nil {
			return err
		}
		changeDir := changeDir(root, name)
		jp, mp, err := handoff.WritePack(changeDir, filepath.Join(changeDir, ".to", "handoff"), rec, jsonBytes, []byte(handoff.Markdown(rec)+sourceContext.String()))
		if err != nil {
			return fmt.Errorf("to handoff: %w", err)
		}
		fmt.Fprintf(cmd.OutOrStdout(), "wrote %s\nwrote %s\n", jp, mp)
		return nil
	}

	if jsonMode {
		return printJSON(cmd, map[string]any{
			"schemaVersion": handoff.SchemaVersion,
			"tool":          "to",
			"change":        name,
			"operationId":   recOperationID(name, st, plan),
			"generated":     opid.New().Now().Format(time.RFC3339),
			"phase":         st.Phase,
			"progress":      progress,
			"derivedPhase":  st.Phase,
			"repoAliases":   st.Repos,
			"sourceDirs":    sources,
			"artifacts":     toArtifactDigests(plan),
			"nextArgv":      nextArgv,
			// Legacy keys, unchanged for existing consumers.
			"state": st,
			"plan":  excerpt,
			"next":  next,
		})
	}

	cmd.Printf("change: %s\nphase: %s\ncreated: %s\nnext: %s\n", name, st.Phase, st.Created, next)
	cmd.Printf("next argv: %q\n", nextArgv)
	cmd.Print(sourceContext.String())
	if excerpt != "" {
		cmd.Printf("\nplan.md:\n%s\n", excerpt)
	}
	return nil
}

// buildToRecovery assembles the persisted recovery view: identity, phase,
// repo aliases, the plan's digest, and a safe next argv. The plan excerpt and
// evidence text stay out — persisted packs are metadata only (ADR 0027).
func buildToRecovery(name string, st tostate.State, plan string) handoff.Recovery {
	ops := opid.New()
	rec := handoff.Recovery{
		SchemaVersion: handoff.SchemaVersion,
		Tool:          "to",
		Change:        name,
		OperationID:   ops.NewID(),
		Phase:         st.Phase,
		DerivedPhase:  st.Phase,
		RepoAliases:   st.Repos,
		Artifacts:     toArtifactDigests(plan),
		NextArgv:      toNextArgv(name, st.Phase, plan),
	}
	handoff.Stamp(&rec, ops.Now())
	return rec
}

func toArtifactDigests(plan string) []handoff.ArtifactDigest {
	sum := sha256.Sum256([]byte(plan))
	return []handoff.ArtifactDigest{{Path: "plan.md", SHA256: hex.EncodeToString(sum[:])}}
}

// toWorkflowDigests digests the conversion control plane (.workflow) of a
// demoted change, when present, so recovery packs cover the snapshotted
// source (ADR 0042). Returns nil when the change was never converted.
func toWorkflowDigests(changeDir string) []handoff.ArtifactDigest {
	var out []handoff.ArtifactDigest
	_ = filepath.WalkDir(filepath.Join(changeDir, ".workflow"), func(p string, d fs.DirEntry, err error) error {
		if err != nil || !d.Type().IsRegular() {
			return nil
		}
		data, rerr := os.ReadFile(p)
		if rerr != nil {
			return nil
		}
		rel, rerr := filepath.Rel(changeDir, p)
		if rerr != nil {
			return nil
		}
		sum := sha256.Sum256(data)
		out = append(out, handoff.ArtifactDigest{Path: filepath.ToSlash(rel), SHA256: hex.EncodeToString(sum[:])})
		return nil
	})
	sort.Slice(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	return out
}

// toNextArgv picks the safest binary command for a fresh session: the phase
// advance when planning is done, else the read-only status re-ground.
func toNextArgv(name, phase, plan string) []string {
	switch phase {
	case tostate.PhasePlan:
		if len(toplan.Findings(plan)) == 0 {
			return []string{"to", "phase", name}
		}
	case tostate.PhaseDone, tostate.PhaseAbandoned:
		return []string{"to", "doctor"}
	}
	return []string{"to", "status", "--json"}
}

// recOperationID derives a stable per-invocation ID for the interactive view.
func recOperationID(name string, st tostate.State, plan string) string {
	return opid.New().NewID()
}
