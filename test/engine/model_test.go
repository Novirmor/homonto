package engine

import (
	"encoding/json"
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"testing"

	ontostate "github.com/Novirmor/homonto/internal/engines/onto/state"
	tostate "github.com/Novirmor/homonto/internal/engines/to/state"
)

// action is one thing the model check may do: a command (or a user's file
// edit) and what the model of the legal transitions says it does.
type action struct {
	step step
	// model applies the action to the model and reports whether the engine
	// must accept it. It runs before the step, against the model's state.
	model func() bool
	// rare actions are drawn a tenth as often, so sequences get far enough
	// to reach the later gates before a terminal action ends them.
	rare bool
}

func pick(rng *rand.Rand, options []action) action {
	total := 0
	for _, a := range options {
		total += weight(a)
	}
	n := rng.Intn(total)
	for _, a := range options {
		if n -= weight(a); n < 0 {
			return a
		}
	}
	return options[len(options)-1]
}

func weight(a action) int {
	if a.rare {
		return 1
	}
	return 10
}

// modelCheck runs random sequences of actions against a fresh workspace and
// the model in lockstep. After each action the engine must have accepted or
// refused as the model did, and observe must agree with the model's view.
func modelCheck(t *testing.T, seeds, length int, setup func(*testing.T) *workspace,
	start func(*rand.Rand) (actions func() []action, observe func(w *workspace, changed bool) string, view func() string)) {
	t.Helper()
	for seed := 1; seed <= seeds; seed++ {
		t.Run(fmt.Sprintf("seed %d", seed), func(t *testing.T) {
			t.Parallel()
			rng := rand.New(rand.NewSource(int64(seed)))
			w := setup(t)
			actions, observe, view := start(rng)
			var trail []string
			for i := 0; i < length; i++ {
				a := pick(rng, actions())
				want := a.model()
				trail = append(trail, a.step.String())
				accepted, out := true, ""
				if a.step.user != nil {
					a.step.user(w)
				} else {
					var code int
					code, out = w.run(a.step.engine, 0, a.step.argv(w)...)
					accepted = code == 0
				}
				if accepted != want {
					t.Fatalf("after\n  %s\nthe engine %s but the model %s\n%s", strings.Join(trail, "\n  "), verdict(accepted), verdict(want), out)
				}
				if got, wantView := observe(w, accepted && a.step.user == nil), view(); got != wantView {
					t.Fatalf("after\n  %s\nthe engine's records say\n%s\nbut the model says\n%s", strings.Join(trail, "\n  "), got, wantView)
				}
			}
			t.Logf("ended at:\n%s", view())
		})
	}
}

func verdict(accepted bool) string {
	if accepted {
		return "accepted it"
	}
	return "refused it"
}

// toModel is the to workflow: plan → do → done, or abandon from either.
func toModel(rng *rand.Rand) (func() []action, func(*workspace, bool) string, func() string) {
	phase := map[string]string{} // name → plan | do; absent when archived or never made
	checked := map[string]bool{}
	var archived []string // "name phase" of each archived change, in order
	names := []string{"alpha", "beta"}
	actions := func() []action {
		var out []action
		for _, n := range names {
			if phase[n] == "do" && !checked[n] {
				out = append(out, action{step: file("docs/tasks/"+n+"/plan.md", checkedToPlan), model: func() bool {
					checked[n] = true
					return true
				}})
			}
			out = append(out,
				action{step: cmd("to", "new", n), model: func() bool {
					if phase[n] != "" {
						return false
					}
					phase[n] = "plan"
					checked[n] = false
					return true
				}},
				action{step: cmd("to", "phase", n), model: func() bool {
					if phase[n] != "plan" {
						return false
					}
					phase[n] = "do"
					return true
				}},
				action{step: cmd("to", "done", n, "--verified"), model: func() bool { return false }},
				action{step: cmd("to", "done", n, "--verified", "--evidence", "checks passed"), model: func() bool {
					if phase[n] != "do" || !checked[n] {
						return false
					}
					delete(phase, n)
					archived = append(archived, n+" done")
					return true
				}},
				action{step: cmd("to", "done", n), model: func() bool { return false }},
				action{step: cmd("to", "abandon", n), rare: true, model: func() bool {
					if phase[n] == "" {
						return false
					}
					delete(phase, n)
					archived = append(archived, n+" abandoned")
					return true
				}},
			)
		}
		return out
	}
	observe := func(w *workspace, _ bool) string {
		code, out := w.run("to", 0, "status", "--json")
		if code != 0 {
			return "status failed: " + out
		}
		var entries []struct {
			Change, Phase, Error string
		}
		if err := json.Unmarshal([]byte(out), &entries); err != nil {
			return "status output: " + out
		}
		var b strings.Builder
		for _, e := range entries {
			fmt.Fprintf(&b, "%s %s%s\n", e.Change, e.Phase, e.Error)
		}
		// Archives are named by date, then by a counter for a reused name.
		dirs, _ := filepath.Glob(filepath.Join(w.root, "docs", "tasks", "archive", "*"))
		var records []string
		for _, dir := range dirs {
			st, err := tostate.Load(filepath.Join(dir, tostate.FileName))
			if err != nil {
				records = append(records, filepath.Base(dir)+" unreadable")
				continue
			}
			records = append(records, st.Change+" "+st.Phase)
		}
		sort.Strings(records)
		fmt.Fprintf(&b, "archived: %s\n", strings.Join(records, ", "))
		return b.String()
	}
	view := func() string {
		var b strings.Builder
		for _, n := range names {
			if phase[n] != "" {
				fmt.Fprintf(&b, "%s %s\n", n, phase[n])
			}
		}
		records := append([]string(nil), archived...)
		sort.Strings(records)
		fmt.Fprintf(&b, "archived: %s\n", strings.Join(records, ", "))
		return b.String()
	}
	return actions, observe, view
}

func TestToAgreesWithItsModel(t *testing.T) {
	t.Parallel()
	modelCheck(t, 12, 25, toWorkspace, toModel)
}

// ontoChange is the model of one onto change.
type ontoChange struct {
	workflow, phase             string
	abandoned                   bool
	proposal, approach          bool
	isolation, base, verifyPass bool
	design, plan, verification  bool
	tasks, tasksChecked         bool
}

func (c *ontoChange) full() bool { return c.workflow == "full" }

// required reports whether the artifacts needed to leave the current phase
// exist (ontostate.RequiredArtifacts).
func (c *ontoChange) required() bool {
	switch {
	case c.workflow == "light" && (c.phase == "verify" || c.phase == "close"):
		return c.tasks && c.verification
	case c.workflow == "light":
		return c.tasks
	case c.phase == "design":
		return c.tasks && c.design
	case c.phase == "build":
		return c.tasks && c.design && c.plan
	case c.phase == "verify":
		return c.tasks && c.design && c.plan && c.verification
	}
	return true
}

var ontoNext = map[string]string{"open": "design", "design": "build", "build": "verify", "verify": "close"}

// reached records each transition the model accepted, across all seeds.
var reached sync.Map

// advance applies one gated advance and reports whether it passes.
func (c *ontoChange) advance() bool {
	next, ok := ontoNext[c.phase]
	if c.abandoned || !ok || !c.required() {
		return false
	}
	switch {
	case c.phase == "build" && !c.tasksChecked,
		c.phase == "open" && c.full() && !c.proposal,
		next == "build" && c.full() && !c.approach,
		c.phase == "verify" && !c.verifyPass,
		next == "build" && !c.isolation:
		return false
	}
	reached.Store(c.workflow+" "+c.phase+" → "+next, true)
	c.phase = next
	return true
}

// ontoModel is the onto workflow's gated phases from new to close. Every
// action is followed by a commit, as a user keeps the tree clean, so the
// close gate's dirty-tree check never decides.
func ontoModel(rng *rand.Rand) (func() []action, func(*workspace, bool) string, func() string) {
	changes := map[string]*ontoChange{}
	names := []string{"alpha", "beta"}
	live := func(n string) (*ontoChange, bool) {
		c, ok := changes[n]
		return c, ok && !c.abandoned
	}
	// A setter or edit is offered only while it would change something (or
	// the change is missing or abandoned, to exercise the refusal), so the
	// sequences spend their steps moving forward. rare marks the actions
	// that undo progress.
	setter := func(n string, args []string, done func(*ontoChange) bool, set func(*ontoChange), rare bool) []action {
		if c, ok := live(n); ok && done(c) {
			return nil
		}
		return []action{{step: cmd("onto", append([]string{"set"}, args...)...), rare: rare, model: func() bool {
			c, ok := live(n)
			if !ok {
				return false
			}
			set(c)
			return true
		}}}
	}
	write := func(n, file, content string, done func(*ontoChange) bool, set func(*ontoChange), rare bool) []action {
		if c, ok := changes[n]; !ok || done(c) {
			return nil
		}
		return []action{{step: user(func(w *workspace) {
			w.write("docs/changes/"+n+"/"+file, content)
			w.git("add", "-A")
			w.git("commit", "-q", "--allow-empty", "-m", "edit "+file)
		}), rare: rare, model: func() bool {
			set(changes[n])
			return true
		}}}
	}
	actions := func() []action {
		var out []action
		for _, n := range names {
			n := n
			out = append(out,
				action{step: cmd("onto", "new", n), model: func() bool {
					if _, ok := changes[n]; ok {
						return false
					}
					changes[n] = &ontoChange{workflow: "full", phase: "open"}
					return true
				}},
				action{step: cmd("onto", "new", n, "--workflow", "light"), model: func() bool {
					if _, ok := changes[n]; ok {
						return false
					}
					changes[n] = &ontoChange{workflow: "light", phase: "open", tasks: true}
					return true
				}},
				action{step: cmd("onto", "abandon", n), rare: true, model: func() bool {
					c, ok := changes[n]
					if ok {
						c.abandoned = true
					}
					return ok
				}},
				action{step: cmd("onto", "advance", n), model: func() bool {
					c, ok := changes[n]
					return ok && c.advance()
				}},
				action{step: cmd("onto", "advance", n, "--to", "build"), model: func() bool {
					c, ok := changes[n]
					if !ok || c.workflow != "light" || (c.phase != "open" && c.phase != "design") {
						return false
					}
					for c.phase != "build" {
						if !c.advance() {
							return false
						}
					}
					return true
				}},
			)
			out = append(out, setter(n, []string{"proposal-approved", n, "approved"}, func(c *ontoChange) bool { return c.proposal }, func(c *ontoChange) { c.proposal = true }, false)...)
			out = append(out, setter(n, []string{"approach-confirmed", n, "confirmed"}, func(c *ontoChange) bool { return c.approach }, func(c *ontoChange) { c.approach = true }, false)...)
			out = append(out, setter(n, []string{"isolation", n, "branch"}, func(c *ontoChange) bool { return c.isolation }, func(c *ontoChange) { c.isolation = true }, false)...)
			if c, ok := live(n); ok && !c.full() && !c.base {
				out = append(out, setter(n, []string{"base-ref", n, "HEAD"}, func(c *ontoChange) bool { return c.base }, func(c *ontoChange) { c.base = true }, false)...)
				// With no frozen base a light change cannot measure its scope.
				out = append(out, action{step: cmd("onto", "set", "verify-result", n, "pass"), model: func() bool { return false }})
			} else {
				out = append(out, setter(n, []string{"verify-result", n, "pass"}, func(c *ontoChange) bool { return c.verifyPass }, func(c *ontoChange) { c.verifyPass = true }, false)...)
			}
			out = append(out, setter(n, []string{"verify-result", n, "fail"}, func(c *ontoChange) bool { return !c.verifyPass }, func(c *ontoChange) { c.verifyPass = false }, true)...)
			out = append(out, setter(n, []string{"workflow", n, "full"}, func(c *ontoChange) bool { return c.full() }, func(c *ontoChange) {
				c.workflow, c.phase, c.approach, c.verifyPass = "full", "design", false, false
			}, true)...)
			out = append(out, write(n, "design.md", "# Design\n", func(c *ontoChange) bool { return c.design }, func(c *ontoChange) { c.design = true }, false)...)
			out = append(out, write(n, "plan.md", "# Plan\n", func(c *ontoChange) bool { return c.plan }, func(c *ontoChange) { c.plan = true }, false)...)
			out = append(out, write(n, "verification.md", "# Verification\nResult: pass\n", func(c *ontoChange) bool { return c.verification }, func(c *ontoChange) { c.verification = true }, false)...)
			out = append(out, write(n, "tasks.md", "- [x] done\n", func(c *ontoChange) bool { return c.tasksChecked }, func(c *ontoChange) { c.tasks, c.tasksChecked = true, true }, false)...)
			out = append(out, write(n, "tasks.md", "- [x] done\n- [ ] more\n", func(c *ontoChange) bool { return c.tasks && !c.tasksChecked }, func(c *ontoChange) { c.tasks, c.tasksChecked = true, false }, true)...)
		}
		return out
	}
	observe := func(w *workspace, changed bool) string {
		if changed {
			w.git("add", "-A")
			w.git("commit", "-q", "--allow-empty", "-m", "after command")
		}
		var b strings.Builder
		for _, n := range names {
			dir := filepath.Join(w.root, "docs", "changes", n)
			if _, err := os.Stat(dir); os.IsNotExist(err) {
				continue
			}
			st, err := ontostate.LoadChange(dir)
			if err != nil {
				fmt.Fprintf(&b, "%s unreadable: %v\n", n, err)
				continue
			}
			workflow := st.Workflow
			if workflow == "" {
				workflow = "full"
			}
			fmt.Fprintf(&b, "%s %s %s abandoned=%t\n", n, workflow, st.Phase, st.Abandoned)
		}
		return b.String()
	}
	view := func() string {
		var b strings.Builder
		for _, n := range names {
			if c, ok := changes[n]; ok {
				fmt.Fprintf(&b, "%s %s %s abandoned=%t\n", n, c.workflow, c.phase, c.abandoned)
			}
		}
		return b.String()
	}
	return actions, observe, view
}

func TestOntoAgreesWithItsModel(t *testing.T) {
	t.Parallel()
	setup := func(t *testing.T) *workspace {
		w := ontoWorkspace(t)
		w.do(cmd("onto", "init"))
		w.do(commit("onto init"))
		return w
	}
	t.Cleanup(func() {
		for _, workflow := range []string{"full", "light"} {
			for _, from := range []string{"open", "design", "build", "verify"} {
				if _, ok := reached.Load(workflow + " " + from + " → " + ontoNext[from]); !ok {
					t.Errorf("no sequence took a %s change from %s to %s; add seeds or length", workflow, from, ontoNext[from])
				}
			}
		}
	})
	modelCheck(t, 12, 120, setup, ontoModel)
}
