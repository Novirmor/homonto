package catalog

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// These scenarios check conflicting shipped instructions, not model compliance.
// Executable preset recovery is covered by TestWorkflowPromptCLISequences.
func TestWorkflowPolicyScenarios(t *testing.T) {
	for _, tc := range []struct {
		name, file   string
		want, forbid []string
	}{
		{"explicit full choice for small bug", "skills/onto-open/SKILL.md",
			[]string{"full-onto choice stays full", "Never redirect selected full work to a preset"},
			[]string{"if the request fits a preset, hand over"}},
		{"defect after passing verification", "skills/onto/references/recovery.md",
			[]string{"autonomous repair even after verification passed", "No new consent is needed", "Result: superseded", "verify-result <name> pending", "Keep the recorded phase"},
			[]string{"both need explicit user intent"}},
		{"preset verify repair", "skills/onto-verify/SKILL.md",
			[]string{"| light |", "`onto-light` step 2", "failing-test-first execution for a bug", "Do not create a plan or design for a preset repair"},
			[]string{"| fix |", "| tweak |"}},
		{"preset direct build entry", "skills/onto-build/SKILL.md",
			[]string{"return to `onto-light` step 2", "no new design or plan requirement"},
			[]string{"~200 lines"}},
		{"unavailable to skeptic", "skills/to-done/SKILL.md",
			[]string{"dispatch or the worker is unavailable", "perform the claim/gap checks directly", "Explicit independent-review requirements still block", "Never label direct review a completed skeptic pass"}, nil},
		{"denial is not unavailable dispatch", "skills/homonto/references/execution.md",
			[]string{"Tool permission denied", "no direct execution or alternate tool as a workaround", "an unsuccessful attempt is not absence", "explicitly requires independent review", "record the dependency and next executable task"}, nil},
		{"permission block returns to the coordinator", "skills/homonto/references/execution.md",
			[]string{"## Permission blocks", "hands the assignment back to you", "Homonto worker permission blocks",
				"run it yourself and re-dispatch", "never re-run that action on your own", "native question dialog",
				"sends you the output or the missing information", "Inspect any partial edits", "**Permission block:**"},
			[]string{"| Honor the denial;"}},
		{"permission block is triaged before it stops the task", "skills/homonto/references/autonomy.md",
			[]string{"[permission-block triage](execution.md#permission-blocks) first"}, nil},
		{"unchanged evidence across phases", "skills/homonto/references/execution.md",
			[]string{"may satisfy multiple checkpoints", "unchanged", "coverage matches the claim", "uncertain provenance requires a rerun", "merge/conflict resolution invalidates"}, nil},
		{"configuration and test-count eligibility", "skills/homonto/references/workflow-selection.md",
			[]string{"Test count alone never forces escalation", "private implementation detail need not", "new public contract or migration requires full onto", "Informational questions"},
			[]string{"5+ new test cases"}},
		{"light applies skeptic policy and escalates", "skills/onto-light/SKILL.md",
			[]string{"`workflow: light`", "workflow-selection.md#eligibility-and-escalation",
				"configured final", "measures `full`", "security-sensitive surface",
				"The binary refuses `verify-scale full` for a light change", "Never default a bug to `tdd-mode direct`"},
			[]string{"≤5 files", "optional skeptic", "uses full verification and its required skeptics"}},
		{"light command defers eligibility and verification", "commands/onto-light.md",
			[]string{"eligibility", "verification", "`onto-light` skill", "configured final review"},
			[]string{"≤5 files"}},
		{"light verify uses skeptic policy", "skills/onto-verify/references/adversarial.md",
			[]string{"Both verification scales", "final skeptic policy"}, []string{"one skeptic, optional"}},
		{"two source files and six tests", "skills/homonto/references/workflow-selection.md",
			[]string{"at most five non-test files", "excluding tests and workflow bookkeeping", "Test count alone never forces escalation"}, nil},
		{"one security-sensitive file", "skills/homonto/references/workflow-selection.md",
			[]string{"needs full-scale verification, so it is not light", "escalate a light change that reaches one"},
			[]string{"needs full verification even if its preset still fits"}},
		{"intermittent and multi-component failures", "skills/homonto/references/debugging.md",
			[]string{"If reproduction is unreliable", "gather evidence", "inputs, outputs", "without exposing secrets", "working path", "one variable at a time", "3 failed hypotheses", "outside the assigned scope"}, nil},
		{"native decision channel", "skills/homonto/references/autonomy.md",
			[]string{"OpenCode's built-in `question` tool", "Do not substitute a question in ordinary chat", "unavailable, denied, or dismissed", "never infer consent"}, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			text := hPromptText(t, tc.file)
			for _, want := range tc.want {
				if !strings.Contains(text, want) {
					t.Errorf("%s missing %q", tc.file, want)
				}
			}
			for _, forbid := range tc.forbid {
				if strings.Contains(text, forbid) {
					t.Errorf("%s retains conflicting instruction %q", tc.file, forbid)
				}
			}
		})
	}
}

func TestExecutionPathsLoadSharedDebuggingOnFailure(t *testing.T) {
	for _, file := range []string{
		"skills/onto-build/SKILL.md", "skills/onto-light/SKILL.md",
		"skills/to-do/SKILL.md",
	} {
		text := hPromptText(t, file)
		if !strings.Contains(text, "../homonto/references/debugging.md") {
			t.Errorf("%s must load shared debugging for failures", file)
		}
	}
}

func TestPresetPoliciesShareEligibilityAndKeepRepairContracts(t *testing.T) {
	for _, preset := range []string{"light"} {
		text := hPromptText(t, "skills/onto-"+preset+"/SKILL.md")
		for _, want := range []string{"workflow-selection.md#eligibility-and-escalation", "execution.md", "inline Owner/Repo/Cwd/Files/Change/Verify repair task", "recorded phase", "Invalidate the old passing result", "no style receipt required"} {
			if !strings.Contains(text, want) {
				t.Errorf("%s lacks %q", preset, want)
			}
		}
		for _, forbid := range []string{"5+ new test cases", "config **keys are added or removed**", "scope exceeds a single function/module"} {
			if strings.Contains(text, forbid) {
				t.Errorf("%s duplicates obsolete eligibility %q", preset, forbid)
			}
		}
	}
}

func TestWorkflowTriggersAndTechnicalProse(t *testing.T) {
	for _, standalone := range []string{"grilling", "handoff"} {
		text := hPromptText(t, "skills/"+standalone+"/SKILL.md")
		if !strings.Contains(text, "OpenCode's built-in `question` tool") || !strings.Contains(text, "standalone mode") {
			t.Errorf("%s must preserve native question behavior without shared skills", standalone)
		}
	}
	for _, workflow := range []string{"onto", "to"} {
		text := hPromptText(t, "skills/"+workflow+"/SKILL.md")
		if !strings.Contains(text, "explicitly selected") || !strings.Contains(text, "informational questions do not start a change") {
			t.Errorf("%s description must distinguish selected execution from questions", workflow)
		}
		for _, file := range []string{"SKILL.md", "references/phrases.md", "references/structures.md", "references/examples.md"} {
			text := hPromptText(t, "skills/"+workflow+"-no-slop/"+file)
			for _, forbid := range []string{"Kill all adverbs", "all adverbs", "Every sentence needs a human subject", "No passive constructions", "Two items beat three", "No em dashes"} {
				if strings.Contains(text, forbid) {
					t.Errorf("%s/%s retains mechanical ban %q", workflow, file, forbid)
				}
			}
		}
		style := hPromptText(t, "skills/"+workflow+"-no-slop/SKILL.md")
		for _, want := range []string{"Preserve accuracy", "normative requirements", "literal commands", "captured output", "No numeric score"} {
			if !strings.Contains(style, want) {
				t.Errorf("%s prose policy lacks %q", workflow, want)
			}
		}
	}
}

func TestExtractedWorkflowPoliciesMaterialize(t *testing.T) {
	c, err := New()
	if err != nil {
		t.Fatal(err)
	}
	for _, workflow := range []string{"onto", "to", "h"} {
		t.Run(workflow, func(t *testing.T) {
			entries, err := c.Expand([]string{workflow})
			if err != nil {
				t.Fatal(err)
			}
			var names []string
			for _, entry := range entries {
				names = append(names, entry.Name)
			}
			dir := t.TempDir()
			if err := c.Materialize(dir, names, "none", "none", "", nil); err != nil {
				t.Fatal(err)
			}
			files := []string{"homonto/references/execution.md", "homonto/references/workflow-selection.md", "homonto/references/autonomy.md", "homonto/references/debugging.md", "homonto/references/review-triage.md"}
			switch workflow {
			case "h":
				// Planning and feedback must resolve their shared instructions
				// even when neither an engine nor standalone grilling is installed.
				files = append(files,
					"h-grill/SKILL.md", "h-grill/references/interview.md", "h-wayfinder/SKILL.md",
					"h-spec/SKILL.md", "h-spec/references/planning.md", "h-tickets/SKILL.md",
					"h-spike-ticket/SKILL.md", "h-spike-ticket/references/tickets.md",
					"h-resolve-ticket/references/autonomy.md", "h-review-pr/SKILL.md",
					"h-address-feedback/SKILL.md", "h-spec/references/batches.md")
				for _, name := range names {
					if strings.HasSuffix(name, "-batch") {
						files = append(files, name+"/SKILL.md")
					}
				}
			case "onto":
				files = append(files, "onto/references/delivery.md", "onto/SKILL.md", "onto-open/SKILL.md", "onto-design/SKILL.md", "onto-verify/SKILL.md", "onto-verify/references/adversarial.md", "onto-close/SKILL.md")
				files = append(files, "onto/references/discovery.md", "onto/references/recovery.md", "onto-close/references/integration.md", "onto-build/SKILL.md", "onto-build/references/subagent-protocol.md", "onto-light/SKILL.md")
			case "to":
				files = append(files, "to-do/SKILL.md", "to-done/SKILL.md", "to/references/recovery.md")
			}
			for _, file := range files {
				data, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(file)))
				if err != nil || len(data) == 0 {
					t.Fatalf("installed policy %s absent/empty: %v", file, err)
				}
				// New reference extraction must preserve relative links, not merely
				// leave files somewhere in the embedded catalog.
				for _, match := range regexp.MustCompile(`\]\(([^)#]+\.md)(?:#[^)]*)?\)`).FindAllSubmatch(data, -1) {
					target := filepath.Join(dir, filepath.Dir(filepath.FromSlash(file)), string(match[1]))
					if _, err := os.Stat(target); err != nil {
						t.Errorf("installed %s has broken policy link %s: %v", file, match[1], err)
					}
				}
			}
		})
	}
}

// Every worker hands a denied or rejected tool call back instead of working
// around it, and the coordinator owns the triage (ADR 0077).
// Retain the existing checks for workers the evals lane does not run yet.
func TestCoordinatorTriagesPermissionBlocks(t *testing.T) {
	c, err := New()
	if err != nil {
		t.Fatal(err)
	}
	for name := range c.subagents {
		if name == "homonto" || name == "to-implementer" {
			continue
		}
		text := hPromptText(t, "subagents/"+name+".md")
		for _, want := range []string{"return a `Permission block` to the coordinator", "Never retry, rephrase or switch tools to get around it."} {
			if !strings.Contains(text, want) {
				t.Errorf("%s missing %q", name, want)
			}
		}
	}
	if text := hPromptText(t, "subagents/homonto.md"); !strings.Contains(text, "homonto/references/execution.md#permission-blocks") {
		t.Error("coordinator must triage worker permission blocks")
	}
}
