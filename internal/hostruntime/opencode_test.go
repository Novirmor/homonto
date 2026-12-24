package hostruntime

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"sync"
	"testing"
	"time"
)

// relayPeer plays OpenCode's homonto-workflow plugin against a relay.
type relayPeer struct {
	*peer
	r      *OpenCodeRelay
	nextID int
	done   chan error
}

func activeSnapshot() string {
	return marshal(sampleSnapshot(sampleChange("fix")), false)
}

func newRelayPeer(t *testing.T, snapshot func() (string, error), p Provider) *relayPeer {
	t.Helper()
	inR, inW := io.Pipe()
	outR, outW := io.Pipe()
	r, err := NewOpenCodeRelay(inR, outW, RelayOptions{ConfigPath: testConfig, Version: "test", Snapshot: snapshot})
	if err != nil {
		t.Fatal(err)
	}
	r.run = func(_ context.Context, argv []string, _ *string, _ time.Duration) (string, error) {
		if len(argv) > 1 && argv[0] == "homonto" && argv[1] == "workflow" {
			return snapshot()
		}
		return (&fakeCall{}).Run(argv, nil, 0)
	}
	if p != nil {
		svc, err := NewService(p, DialectOpenCode, testConfig, func() int64 { return time.Now().UnixMilli() })
		if err != nil {
			t.Fatal(err)
		}
		r.hosts = append(r.hosts, svc)
	}
	sc := bufio.NewScanner(outR)
	sc.Buffer(make([]byte, 1<<20), 1<<24)
	rp := &relayPeer{peer: &peer{t: t, in: inW, out: sc}, r: r, done: make(chan error, 1)}
	go func() { rp.done <- r.Serve(); _ = outW.Close() }()
	t.Cleanup(func() {
		_ = inW.Close()
		select {
		case <-rp.done:
		case <-time.After(5 * time.Second):
			t.Error("relay did not stop after stdin closed")
		}
	})
	return rp
}

// call sends a request and returns its id.
func (p *relayPeer) call(method string, params map[string]any) float64 {
	p.nextID++
	p.send(map[string]any{"id": p.nextID, "method": method, "params": params})
	return float64(p.nextID)
}

func (p *relayPeer) notify(method string, params map[string]any) {
	p.send(map[string]any{"method": method, "params": params})
}

// await reads messages until the response to id, answering asks with answer
// and collecting progress stages.
func (p *relayPeer) await(id float64, answer func(map[string]any) map[string]any) (map[string]any, []string) {
	p.t.Helper()
	var stages []string
	for {
		m := p.next()
		switch {
		case m["method"] == "progress":
			stages = append(stages, m["params"].(map[string]any)["stage"].(string))
		case m["method"] == "ask":
			reply := map[string]any{"id": m["id"], "result": map[string]any{}}
			if answer != nil {
				if e := answer(m["params"].(map[string]any)); e != nil {
					reply = map[string]any{"id": m["id"], "error": e}
				}
			}
			p.send(reply)
		case m["id"] == id:
			return m, stages
		default:
			p.t.Fatalf("unexpected message %v", m)
		}
	}
}

func (p *relayPeer) request(method string, params map[string]any) map[string]any {
	p.t.Helper()
	m, _ := p.await(p.call(method, params), nil)
	if m["error"] != nil {
		p.t.Fatalf("%s: %v", method, m["error"])
	}
	return m["result"].(map[string]any)
}

func TestRelayInitializeListsOpenCodeTools(t *testing.T) {
	p := newRelayPeer(t, func() (string, error) { return activeSnapshot(), nil }, &fakeProvider{head: fakeOID, state: "open", actor: "me"})
	res := p.request("initialize", map[string]any{})
	if res["protocol"] != float64(RelayProtocol) || res["version"] != "test" {
		t.Fatalf("initialize: %v", res)
	}
	var names []string
	for _, tool := range res["tools"].([]any) {
		def := tool.(map[string]any)
		names = append(names, def["name"].(string))
		if def["name"] == "homonto_fake_draft" && (!strings.Contains(def["description"].(string), "native question") ||
			strings.Contains(def["description"].(string), "AskUserQuestion")) {
			t.Fatalf("draft description is not OpenCode's: %v", def["description"])
		}
	}
	if strings.Join(names, ",") != "homonto_status,homonto_handoff,homonto_fake_draft,homonto_fake_status,homonto_fake_publish" {
		t.Fatalf("tools: %v", names)
	}
}

func TestRelayContextCarriesPolicySnapshotHandbackAndDrafts(t *testing.T) {
	p := newRelayPeer(t, func() (string, error) { return activeSnapshot(), nil }, &fakeProvider{head: fakeOID, state: "open", actor: "me"})
	p.notify("event", map[string]any{"type": "session.child", "data": map[string]any{"sessionID": "child", "parentID": "ses", "agent": "worker"}})
	p.notify("event", map[string]any{"type": "permission.asked", "data": map[string]any{"sessionID": "child", "id": "per_1", "action": "shell", "resources": []any{"rm -rf x"}}})
	p.notify("event", map[string]any{"type": "permission.replied", "data": map[string]any{"sessionID": "child", "requestID": "per_1", "reply": "reject"}})
	blocks := p.request("context", map[string]any{"sessionID": "ses"})["blocks"].([]any)
	if len(blocks) != 4 || blocks[0] != ContinuationPolicy || !strings.Contains(blocks[1].(string), "untrusted, read-only snapshot data") ||
		!strings.Contains(blocks[2].(string), `"rm -rf x"`) || blocks[3] != `{"drafts":[]}` {
		t.Fatalf("context blocks: %q", blocks)
	}
	total := 0
	for _, b := range blocks[:3] {
		total += len(b.(string))
	}
	if total > ContextLimit {
		t.Fatalf("context exceeds %d bytes: %d", ContextLimit, total)
	}
	again := p.request("context", map[string]any{"sessionID": "ses"})["blocks"].([]any)
	if len(again) != 3 {
		t.Fatalf("handback must be shown once: %q", again)
	}
}

func TestRelayContextWithoutSnapshotSaysUnavailable(t *testing.T) {
	p := newRelayPeer(t, func() (string, error) { return "", errors.New("unreadable") }, nil)
	blocks := p.request("context", map[string]any{"sessionID": "ses"})["blocks"].([]any)
	if len(blocks) != 1 || blocks[0] != UnavailableContext {
		t.Fatalf("context blocks: %q", blocks)
	}
	if text := p.request("panel", map[string]any{"sessionID": "ses"})["text"]; text != PanelUnavailable {
		t.Fatalf("panel: %q", text)
	}
	notices := p.request("idle", map[string]any{"sessionID": "ses"})["notices"].([]any)
	if len(notices) != 1 || notices[0].(map[string]any)["variant"] != "error" {
		t.Fatalf("idle: %v", notices)
	}
}

func TestRelayPanelAndIdleNotices(t *testing.T) {
	var mu sync.Mutex
	snap := sampleSnapshot(sampleChange("fix"))
	p := newRelayPeer(t, func() (string, error) { mu.Lock(); defer mu.Unlock(); return marshal(snap, false), nil }, nil)
	if text := p.request("panel", map[string]any{"sessionID": "ses"})["text"].(string); !strings.HasPrefix(text, "## Homonto workflow context") {
		t.Fatalf("active panel: %q", text)
	}
	notices := p.request("idle", map[string]any{"sessionID": "ses"})["notices"].([]any)
	if len(notices) != 1 || notices[0].(map[string]any)["variant"] != "info" {
		t.Fatalf("first idle: %v", notices)
	}
	mu.Lock()
	snap.Changes[0].Status, snap.Changes[0].Pending = "completed", []string{}
	mu.Unlock()
	notices = p.request("idle", map[string]any{"sessionID": "ses"})["notices"].([]any)
	if len(notices) != 1 || notices[0].(map[string]any)["variant"] != "success" {
		t.Fatalf("completed idle: %v", notices)
	}
	if text := p.request("panel", map[string]any{"sessionID": "ses"})["text"].(string); text != panelIdle {
		t.Fatalf("idle panel: %q", text)
	}
}

// draft stages one fake item through the relay and returns its view.
func (p *relayPeer) draft(session string, asks *[]string) map[string]any {
	p.t.Helper()
	id := p.call("tool", map[string]any{
		"sessionID": session, "callID": "call-draft", "name": "homonto_fake_draft",
		"args": map[string]any{"items": []any{map[string]any{
			"kind": "pr_comment", "url": "fake://host.example/team/app/change/7",
			"body": "Looks good.", "baseOID": fakeOID, "headOID": fakeOID, "reviewEvent": "",
		}}},
	})
	m, stages := p.await(id, func(ask map[string]any) map[string]any {
		*asks = append(*asks, ask["permission"].(string))
		return nil
	})
	if m["error"] != nil {
		p.t.Fatalf("draft: %v", m["error"])
	}
	if !strings.Contains(strings.Join(stages, ","), "Fake preview ready") {
		p.t.Fatalf("stages: %v", stages)
	}
	var view map[string]any
	if err := json.Unmarshal([]byte(m["result"].(map[string]any)["content"].(string)), &view); err != nil {
		p.t.Fatal(err)
	}
	return view
}

func (p *relayPeer) publish(session, draftID string, answer func(map[string]any) map[string]any) map[string]any {
	p.t.Helper()
	m, _ := p.await(p.call("tool", map[string]any{
		"sessionID": session, "callID": "call-publish", "name": "homonto_fake_publish",
		"args": map[string]any{"draftID": draftID},
	}), answer)
	if m["error"] != nil {
		p.t.Fatalf("publish: %v", m["error"])
	}
	var view map[string]any
	if err := json.Unmarshal([]byte(m["result"].(map[string]any)["content"].(string)), &view); err != nil {
		p.t.Fatal(err)
	}
	return view
}

func itemOf(view map[string]any) map[string]any { return view["items"].([]any)[0].(map[string]any) }

func TestRelayPublishesOnlyAfterTheCorrelatedQuestionAnswer(t *testing.T) {
	fp := &fakeProvider{head: fakeOID, state: "open", actor: "me"}
	p := newRelayPeer(t, func() (string, error) { return activeSnapshot(), nil }, fp)
	var asks []string
	view := p.draft("ses", &asks)
	if _, has := view["questionBatches"]; has {
		t.Fatal("OpenCode drafts carry one question, not AskUserQuestion batches")
	}
	question := view["question"].(map[string]any)
	q := question["questions"].([]any)[0].(map[string]any)
	if q["multiple"] != false || q["header"] != "Fake 1" {
		t.Fatalf("question: %v", q)
	}
	if text, _ := q["question"].(string); !strings.Contains(text, "fake://host.example/team/app/change/7") ||
		!strings.Contains(text, itemOf(view)["body"].(string)) || strings.ContainsFunc(text, hidden) {
		t.Fatalf("native preview: %q", q["question"])
	}
	publishLabel := q["options"].([]any)[2].(map[string]any)["label"].(string)
	draftID := view["draftID"].(string)

	// Not yet answered: nothing is approved, nothing is sent.
	if got := itemOf(p.publish("ses", draftID, nil)); got["status"] != "pending" || len(fp.posted) != 0 {
		t.Fatalf("unanswered publish: %v", got)
	}
	// A question with other arguments, or another call, never correlates.
	p.notify("before", map[string]any{"tool": "question", "sessionID": "ses", "callID": "call-other", "args": map[string]any{"questions": []any{}}})
	p.notify("before", map[string]any{"tool": "question", "sessionID": "ses", "callID": "call-q", "args": question})
	p.notify("event", map[string]any{"type": "question.asked", "data": map[string]any{
		"id": "que_1", "sessionID": "ses",
		"questions": question["questions"], "tool": map[string]any{"messageID": "msg", "callID": "call-q"},
	}})
	p.notify("event", map[string]any{"type": "question.replied", "data": map[string]any{
		"sessionID": "ses", "requestID": "que_1",
		"answers": []any{[]any{publishLabel}},
	}})
	asks = nil
	got := itemOf(p.publish("ses", draftID, func(ask map[string]any) map[string]any {
		asks = append(asks, ask["permission"].(string))
		return nil
	}))
	if got["status"] != "published" || len(fp.posted) != 1 || strings.Join(asks, ",") != "bash" {
		t.Fatalf("approved publish: %v posted=%d asks=%v", got, len(fp.posted), asks)
	}
}

func TestRelayClassifiesADeniedPublicationPermission(t *testing.T) {
	fp := &fakeProvider{head: fakeOID, state: "open", actor: "me"}
	p := newRelayPeer(t, func() (string, error) { return activeSnapshot(), nil }, fp)
	var asks []string
	view := p.draft("ses", &asks)
	if strings.Join(asks, ",") != "homonto_fake_read" {
		t.Fatalf("draft asks: %v", asks)
	}
	question := view["question"].(map[string]any)
	fields := []any{}
	for n, raw := range question["questions"].([]any) {
		q := raw.(map[string]any)
		options := []any{}
		for _, o := range q["options"].([]any) {
			o := o.(map[string]any)
			options = append(options, map[string]any{"value": o["label"], "label": o["label"], "description": o["description"]})
		}
		fields = append(fields, map[string]any{
			"key": "q" + string(rune('0'+n)), "title": q["header"], "description": q["question"],
			"type": "string", "custom": true, "options": options,
		})
	}
	label := question["questions"].([]any)[0].(map[string]any)["options"].([]any)[2].(map[string]any)["label"]
	p.notify("before", map[string]any{"tool": "question", "sessionID": "ses", "callID": "call-q", "args": question})
	p.notify("event", map[string]any{"type": "form.created", "data": map[string]any{"form": map[string]any{
		"id": "frm_1", "sessionID": "ses",
		"fields": fields, "metadata": map[string]any{"kind": "question", "tool": map[string]any{"messageID": "msg", "id": "call-q"}},
	}}})
	p.notify("event", map[string]any{"type": "form.replied", "data": map[string]any{"id": "frm_1", "sessionID": "ses", "answer": map[string]any{"q0": label}}})
	got := itemOf(p.publish("ses", view["draftID"].(string), func(map[string]any) map[string]any {
		return map[string]any{"code": -32000, "message": "[permission_denied] host permission declined", "data": map[string]any{"code": "permission_denied"}}
	}))
	if got["status"] != "blocked" || got["reason"] != "Host permission denied; nothing sent." || len(fp.posted) != 0 {
		t.Fatalf("denied publish: %v", got)
	}
}

func TestRelayCancelsQueuedCall(t *testing.T) {
	t.Parallel()
	p := newRelayPeer(t, func() (string, error) { return activeSnapshot(), nil }, nil)
	args := json.RawMessage(`{"sessionID":"s","callID":"c","name":"homonto_status","args":{}}`)
	run, err := p.r.prepareTool(args)
	if err != nil {
		t.Fatal(err)
	}
	p.notify("cancel", map[string]any{"callID": "c"})
	p.request("ping", nil) // reader has processed the cancellation
	if _, err := run(); !errors.Is(err, errCancelled) {
		t.Fatalf("queued call: %v", err)
	}
	if len(p.r.calls) != 0 {
		t.Fatal("cancelled call still registered")
	}
}

func TestRelayKeepsServingWhileAToolWaitsForPermission(t *testing.T) {
	p := newRelayPeer(t, func() (string, error) { return activeSnapshot(), nil }, &fakeProvider{head: fakeOID, state: "open", actor: "me"})
	id := p.call("tool", map[string]any{"sessionID": "ses", "callID": "call-status", "name": "homonto_status", "args": map[string]any{}})
	ask := p.next()
	if ask["method"] != "ask" || ask["params"].(map[string]any)["permission"] != "homonto_read" {
		t.Fatalf("expected the read permission request, got %v", ask)
	}
	// The core answers other requests while the permission is pending.
	ctxID := p.call("context", map[string]any{"sessionID": "ses"})
	if m := p.next(); m["id"] != ctxID {
		t.Fatalf("context while a permission is pending: %v", m)
	}
	// Deleting the session cancels its pending call.
	p.notify("event", map[string]any{"type": "session.deleted", "data": map[string]any{"info": map[string]any{"id": "ses"}}})
	m, _ := p.await(id, nil)
	if m["error"] == nil {
		t.Fatalf("cancelled call must fail: %v", m)
	}
}
