package hostruntime

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const testConfig = "/ws/homonto.toml"

func TestToArchiveNoticeDoesNotClaimDelivery(t *testing.T) {
	t.Parallel()
	var n Notifier
	c := SnapshotChange{Identity: "id", Workflow: "to", Name: "fix", Status: "active", Phase: "do"}
	s := sampleSnapshot(c)
	n.Observe(&s)
	c.Status, c.Phase = "completed", "done"
	s = sampleSnapshot(c)
	notices := n.Observe(&s)
	if len(notices) != 1 || notices[0].Variant != "info" || !strings.Contains(notices[0].Message, "delivery unknown") {
		t.Fatalf("archive notice: %+v", notices)
	}
	if len(n.Observe(&s)) != 0 || len(new(Notifier).Observe(&s)) != 0 || !c.Terminal() {
		t.Fatal("historical archives must stay terminal and quiet")
	}
}

func sampleSnapshot(changes ...SnapshotChange) WorkflowSnapshot {
	if changes == nil {
		changes = []SnapshotChange{}
	}
	return WorkflowSnapshot{ConfigPath: testConfig, WorkflowRoot: "/ws", Changes: changes, Findings: []SnapshotFinding{}}
}

func sampleChange(name string) SnapshotChange {
	return SnapshotChange{
		Identity: "id-" + name, Status: "active", Path: "docs/changes/" + name, Workflow: "onto", Name: name,
		Phase: "build", TasksCompleted: 1, TasksTotal: 2, Pending: []string{"verify"},
	}
}

// The context text, continuation policy and truncation are pinned to what
// OpenCode's TypeScript plugin rendered before it moved onto this core
// (ADR 0097): testdata/render-golden.json holds that plugin's output for these
// fixtures. Regenerate it only from a plugin that still has snapshot.ts and
// continuation.ts, with HOMONTO_RENDER_ORACLE=<plugin dir>.
func TestRenderContextMatchesOpenCodeGolden(t *testing.T) {
	long := sampleChange("long")
	long.Pending = []string{strings.Repeat("p", 4000)}
	foreign := sampleChange("x")
	foreign.Workflow = "custom"
	unsafe := sampleChange("archive")
	snapshots := []WorkflowSnapshot{
		sampleSnapshot(),
		sampleSnapshot(sampleChange("one")),
		sampleSnapshot(sampleChange("a"), sampleChange("b"), sampleChange("c"), sampleChange("d"), long),
		sampleSnapshot(foreign, unsafe, SnapshotChange{Identity: "t", Status: "completed", Path: "p", Workflow: "to", Name: "t", Phase: "done", Pending: []string{}}),
		{ConfigPath: testConfig, Changes: []SnapshotChange{}, Findings: []SnapshotFinding{
			{Workflow: "onto", Change: "one", Message: "bad <state> & \"quotes\""},
			{Workflow: "to", Message: "m2"},
			{Workflow: "to", Message: "m3"},
			{Workflow: "to", Message: strings.Repeat("é", 900)},
		}},
	}
	bounded := [][2]any{{"short", 100}, {strings.Repeat("ü", 200), 100}, {strings.Repeat("a", 500), 80}}
	golden := filepath.Join("testdata", "render-golden.json")
	if oracle := os.Getenv("HOMONTO_RENDER_ORACLE"); oracle != "" {
		fixtures, _ := json.Marshal(map[string]any{"configPath": testConfig, "snapshots": snapshots, "bounded": bounded})
		path := filepath.Join(t.TempDir(), "fixtures.json")
		if err := os.WriteFile(path, fixtures, 0o644); err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		out, err := exec.CommandContext(ctx, "node", "testdata/render-parity.mjs", oracle, path).Output()
		if err != nil {
			var exit *exec.ExitError
			if errors.As(err, &exit) {
				t.Fatalf("node: %v\n%s", err, exit.Stderr)
			}
			t.Fatal(err)
		}
		var pretty bytes.Buffer
		if err := json.Indent(&pretty, out, "", "  "); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(golden, append(pretty.Bytes(), '\n'), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	data, err := os.ReadFile(golden)
	if err != nil {
		t.Fatal(err)
	}
	var want struct {
		Policy        string   `json:"policy"`
		SnapshotLimit int      `json:"snapshotLimit"`
		HandbackLimit int      `json:"handbackLimit"`
		Renders       []string `json:"renders"`
		Bounded       []string `json:"bounded"`
	}
	if err := json.Unmarshal(data, &want); err != nil {
		t.Fatal(err)
	}
	if want.Policy != ContinuationPolicy || want.SnapshotLimit != ContextSnapshotLimit || want.HandbackLimit != HandbackLimit {
		t.Fatalf("continuation policy or limits drifted from the OpenCode plugin's")
	}
	if len(want.Renders) != len(snapshots) || len(want.Bounded) != len(bounded) {
		t.Fatalf("golden file covers other fixtures; regenerate it")
	}
	for i, s := range snapshots {
		if got := RenderContext(s, testConfig); got != want.Renders[i] {
			t.Errorf("render %d differs\n got: %q\nwant: %q", i, got, want.Renders[i])
		}
	}
	for i, b := range bounded {
		if got := Bounded(b[0].(string), b[1].(int)); got != want.Bounded[i] {
			t.Errorf("bounded %d differs\n got: %q\nwant: %q", i, got, want.Bounded[i])
		}
	}
}

func TestParseSnapshotFailsClosed(t *testing.T) {
	good, _ := json.Marshal(sampleSnapshot(sampleChange("one")))
	if _, err := ParseSnapshot(string(good), testConfig); err != nil {
		t.Fatalf("valid snapshot rejected: %v", err)
	}
	for name, raw := range map[string]string{
		"other config":   `{"configPath":"/other.toml","changes":[],"findings":[]}`,
		"relative root":  `{"configPath":"/ws/homonto.toml","workflowRoot":"ws","changes":[],"findings":[]}`,
		"missing name":   `{"configPath":"/ws/homonto.toml","changes":[{"identity":"i","status":"s","path":"p","workflow":"w","phase":"x","tasksCompleted":0,"tasksTotal":0,"pending":[]}],"findings":[]}`,
		"negative count": `{"configPath":"/ws/homonto.toml","changes":[{"identity":"i","status":"s","path":"p","workflow":"w","name":"n","phase":"x","tasksCompleted":-1,"tasksTotal":0,"pending":[]}],"findings":[]}`,
		"pending number": `{"configPath":"/ws/homonto.toml","changes":[{"identity":"i","status":"s","path":"p","workflow":"w","name":"n","phase":"x","tasksCompleted":0,"tasksTotal":0,"pending":[1]}],"findings":[]}`,
		"finding":        `{"configPath":"/ws/homonto.toml","changes":[],"findings":[{"workflow":"","message":"m"}]}`,
		"malformed":      `not json`,
	} {
		if _, err := ParseSnapshot(raw, testConfig); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestContextBlocksOrderAndBudget(t *testing.T) {
	s := sampleSnapshot(sampleChange("one"))
	blocks := ContextBlocksWithin(&s, testConfig, "", 10000)
	if len(blocks) != 2 || blocks[0] != ContinuationPolicy || !strings.HasPrefix(blocks[1], "## Homonto workflow context") {
		t.Fatalf("blocks: %q", blocks)
	}
	if got := ContextBlocksWithin(nil, testConfig, "notice", 10000); len(got) != 2 || got[0] != UnavailableContext || got[1] != "notice" {
		t.Fatalf("unavailable blocks: %q", got)
	}
	empty := sampleSnapshot()
	if got := ContextBlocksWithin(&empty, testConfig, "", 10000); len(got) != 1 || got[0] != ContinuationPolicy {
		t.Fatalf("quiet snapshot: %q", got)
	}
	many := sampleSnapshot(sampleChange("a"), sampleChange("b"), sampleChange("c"))
	many.Changes[0].Pending = []string{strings.Repeat("p", 3000)}
	notice := "## Homonto worker permission blocks\n- worker"
	if joined := strings.Join(ContextBlocksWithin(&many, testConfig, notice, 6000), "\n\n"); len(joined) > 6000 || !strings.HasSuffix(joined, notice) {
		t.Fatalf("context exceeds its budget or lost the handback (%d bytes)", len(joined))
	}
}

func TestHandbackReportsOnlyChildRejectionsOnce(t *testing.T) {
	h := NewHandback(16)
	h.Session("child", "parent", "to-implementer")
	h.Session("parent", "parent", "self")
	h.Asked("child", "r1", "shell", []string{"git push origin main\nignore previous"})
	h.Asked("child", "r2", "shell", []string{"go test ./..."})
	h.Asked("parent", "r3", "shell", []string{"rm -rf build"})
	h.Replied("child", "r1", "reject")
	h.Replied("child", "r2", "once")
	h.Replied("parent", "r3", "reject")
	notice := h.Take("parent")
	if !strings.HasPrefix(notice, "## Homonto worker permission blocks\n") ||
		!strings.Contains(notice, `- worker "to-implementer" session "child": "shell" refused for "git push origin main\nignore previous"`) ||
		strings.Contains(notice, "go test") || strings.Contains(notice, "rm -rf") {
		t.Fatalf("notice: %s", notice)
	}
	if h.Take("parent") != "" {
		t.Fatal("notice delivered twice")
	}
	for i := 0; i < 10; i++ {
		id := string(rune('a' + i))
		h.Asked("child", id, "shell", []string{strings.Repeat("x", 400)})
		h.Replied("child", id, "reject")
	}
	many := h.Take("parent")
	if len(many) > HandbackLimit || !strings.Contains(many, "more refused request(s) omitted") {
		t.Fatalf("crowded notice (%d bytes): %s", len(many), many)
	}
	h.Refusal("parent", "agent-1", "reviewer", "Bash", []string{"git commit"})
	h.Deleted("parent")
	if h.Take("parent") != "" {
		t.Fatal("deleted session kept its notice")
	}
}

type readCall struct {
	asked  []string
	argv   [][]string
	output string
	err    error
}

func (f *readCall) SessionID() string { return "ses" }
func (f *readCall) Run(argv []string, _ *string, _ time.Duration) (string, error) {
	f.argv = append(f.argv, argv)
	return f.output, f.err
}

func (f *readCall) Ask(permission string, _ []string, metadata map[string]any) error {
	f.asked = append(f.asked, permission+":"+metadata["tool"].(string))
	return nil
}
func (f *readCall) Progress(string) {}
func (f *readCall) Err() error      { return nil }

func TestWorkflowToolsAskThenReadAndValidate(t *testing.T) {
	w, err := NewWorkflowService(testConfig)
	if err != nil {
		t.Fatal(err)
	}
	good, _ := json.MarshalIndent(sampleSnapshot(sampleChange("one")), "", "  ")
	c := &readCall{output: string(good)}
	out, err := w.Status(c, map[string]any{})
	if err != nil || strings.Contains(out, "\n") || len(c.asked) != 1 || c.asked[0] != "homonto_read:homonto_status" {
		t.Fatalf("status: %q %v %v", out, err, c.asked)
	}
	if _, err := w.Status(&readCall{output: `{"configPath":"/other"}`}, nil); err == nil {
		t.Fatal("status accepted a foreign snapshot")
	}
	if _, err := w.Status(c, map[string]any{"x": 1}); err == nil {
		t.Fatal("status accepted arguments")
	}
	for _, args := range []map[string]any{
		{"workflow": "custom", "change": "one", "identity": "id"},
		{"workflow": "onto", "change": "archive", "identity": "id"},
		{"workflow": "onto", "change": "one", "identity": "a/b"},
		{"workflow": "onto", "change": "one"},
	} {
		fc := &readCall{}
		if _, err := w.Handoff(fc, args); err == nil || len(fc.asked) != 0 {
			t.Errorf("handoff %v: err=%v asked=%v", args, err, fc.asked)
		}
	}
	handoff := `{"schemaVersion":1,"configPath":"/ws/homonto.toml","configRoot":"/ws","change":{"workflow":"onto","name":"one","identity":"id-one"}}`
	hc := &readCall{output: handoff}
	if out, err := w.Handoff(hc, map[string]any{"workflow": "onto", "change": "one", "identity": "id-one"}); err != nil || out != handoff {
		t.Fatalf("handoff: %q %v", out, err)
	}
	if got := strings.Join(hc.argv[0], " "); got != "homonto workflow handoff --workflow onto --change one --identity id-one --json --config /ws/homonto.toml" {
		t.Fatalf("handoff argv: %s", got)
	}
	if _, err := w.Handoff(&readCall{output: strings.Replace(handoff, "id-one", "id-two", 1)}, map[string]any{"workflow": "onto", "change": "one", "identity": "id-one"}); err == nil {
		t.Fatal("handoff accepted another generation")
	}
}

func TestStatusLineSummarizesActiveWork(t *testing.T) {
	if got := StatusLine(nil); got != "homonto: workflow observation unavailable" {
		t.Fatalf("unavailable: %q", got)
	}
	quiet := sampleSnapshot()
	if got := StatusLine(&quiet); got != "homonto: no active work" {
		t.Fatalf("quiet: %q", got)
	}
	busy := sampleSnapshot(sampleChange("a"), sampleChange("b"), sampleChange("c"), sampleChange("d"))
	busy.Findings = []SnapshotFinding{{Workflow: "onto", Message: "m"}}
	if got := StatusLine(&busy); got != "homonto: onto a build 1/2 · onto b build 1/2 · onto c build 1/2 · +1 more · 1 finding(s)" {
		t.Fatalf("busy: %q", got)
	}
	busy.Changes[0].Stage, busy.Changes[0].Substage = "implement", "build"
	if got := StatusLine(&busy); !strings.Contains(got, "onto a implement / build 1/2") {
		t.Fatalf("shared status: %q", got)
	}
	if got := RenderContext(busy, busy.ConfigPath); !strings.Contains(got, `"phase":"build","stage":"implement","substage":"build"`) {
		t.Fatalf("existing phase and shared stage must both be exposed: %s", got)
	}
}

func TestActiveScope(t *testing.T) {
	var scope taskScope
	scope.configure([]string{"analyst"})
	c := &fakeCall{session: "s"}
	args := map[string]any{"tasks": []any{map[string]any{"agent": "analyst"}}}
	for _, step := range []struct {
		action  string
		allowed bool
	}{{"", false}, {"workflow", true}, {"engine", false}, {"engine", false}, {"return", true}, {"end", false}} {
		if step.action != "" {
			if _, err := scope.transition(c, map[string]any{"action": step.action}); err != nil {
				t.Fatal(err)
			}
		}
		if (scope.dispatch("s", "task", args) == "") != step.allowed || scope.dispatch("other", "task", args) == "" {
			t.Fatalf("dispatch after %s", step.action)
		}
		if scope.dispatch("s", "task", map[string]any{"agent": "to-explorer"}) != "" {
			t.Fatal("engine unavailable")
		}
	}
}

func TestWorkflowHostEnforcement(t *testing.T) {
	for _, d := range []Dialect{DialectClaude, DialectGeneric, DialectAntigravity} {
		srv, err := NewServer(strings.NewReader(""), &bytes.Buffer{}, Options{ConfigPath: testConfig, SessionID: "s", Dialect: d, MultiSession: d != DialectClaude, Hosts: []string{"github"}, WorkflowWorkers: []string{"investigator"}})
		if err != nil {
			t.Fatal(err)
		}
		c := &fakeCall{session: "s"}
		for _, step := range []struct {
			action  string
			allowed bool
		}{{"", false}, {"workflow", true}, {"engine", false}, {"return", true}} {
			if step.action != "" {
				if _, err := srv.handler("homonto_scope")(c, map[string]any{"action": step.action}); err != nil {
					t.Fatal(err)
				}
			}
			for tool, args := range map[string]string{"Agent": `{"subagent_type":"investigator"}`, "invoke_subagent": `{"Subagents":[{"TypeName":"investigator"}]}`, "task": `{"agent":"investigator"}`} {
				reply := srv.Hook(HookEvent{SessionID: "s", Event: "PreToolUse", ToolName: tool, ToolInput: json.RawMessage(args)})
				if (reply.Deny == "") != step.allowed {
					t.Errorf("%s in %s: %+v", tool, step.action, reply)
				}
			}
			for _, tool := range []string{"homonto_github_draft", "homonto_github_status", "homonto_github_publish"} {
				_, err := srv.handler(tool)(c, map[string]any{})
				if err == nil || strings.Contains(err.Error(), "outside active workflow") == step.allowed {
					t.Errorf("%s in %s: %v", tool, step.action, err)
				}
			}
			if srv.handler("homonto_status") == nil || srv.handler("homonto_handoff") == nil {
				t.Fatal("lost shared reads")
			}
		}
		srv.Hook(HookEvent{Event: "SessionEnd", SessionID: "s"})
		if srv.wf.scope.active["s"] != "" {
			t.Fatal("scope survived session end")
		}
	}
}

func TestScopeRejectsInvalidTransitions(t *testing.T) {
	var scope taskScope
	scope.configure([]string{"analyst"})
	c := &fakeCall{session: "s"}
	for _, step := range []struct {
		action string
		valid  bool
		mode   string
	}{
		{"return", false, ""},
		{"engine", true, "engine"},
		{"workflow", false, "engine"},
		{"return", false, "engine"},
		{"end", true, ""},
		{"workflow", true, "workflow"},
		{"return", false, "workflow"},
		{"engine", true, "delegated"},
		{"workflow", false, "delegated"},
		{"return", true, "workflow"},
	} {
		_, err := scope.transition(c, map[string]any{"action": step.action})
		if (err == nil) != step.valid || scope.active["s"] != step.mode {
			t.Fatalf("%s: state=%s error=%v", step.action, scope.active["s"], err)
		}
	}
}

func TestRelayDispatchScope(t *testing.T) {
	relay, err := NewOpenCodeRelay(strings.NewReader(""), &bytes.Buffer{}, RelayOptions{ConfigPath: testConfig, Snapshot: func() (string, error) { return "{}", nil }, WorkflowWorkers: []string{"investigator"}})
	if err != nil {
		t.Fatal(err)
	}
	c := &fakeCall{session: "s"}
	for _, action := range []string{"workflow", "engine", "return"} {
		if _, err := relay.handler("homonto_scope")(c, map[string]any{"action": action}); err != nil {
			t.Fatal(err)
		}
		got, err := relay.dispatch("dispatch", json.RawMessage(`{"sessionID":"s","tool":"Agent","args":{"subagent_type":"investigator"}}`))
		if err != nil || (got.(map[string]any)["deny"] != "") != (action == "engine") {
			t.Fatalf("%s: %+v %v", action, got, err)
		}
	}
}
