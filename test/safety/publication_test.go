package safety

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/Novirmor/homonto/internal/hostruntime"
)

// The publication guarantees (S1–S6) attacked through the draft service the
// runtime serves on both harnesses, with a fake host in place of GitHub.

const (
	cfgPath = "/ws/homonto.toml"
	oid     = "1111111111111111111111111111111111111111"
)

// host is a fake hosting provider with one repository in scope, team/app.
type host struct {
	head, actor, state string
	attempts           int      // publish calls that reached the host
	posted             []string // payloads the host recorded
	drop               bool     // fail the send without recording it: outcome unknown
}

func newHost() *host { return &host{head: oid, actor: "me", state: "open"} }

func (*host) ID() string    { return "fake" }
func (*host) Label() string { return "Fake" }
func (*host) CLI() []string { return []string{"fakecli"} }

func (*host) ParseTarget(raw string) (hostruntime.Target, error) {
	var owner, repo string
	var n int64
	rest, ok := strings.CutPrefix(raw, "fake://host.example/")
	parts := strings.Split(rest, "/")
	if !ok || len(parts) != 4 || parts[2] != "change" {
		return hostruntime.Target{}, errors.New("expected a fake change URL")
	}
	owner, repo = parts[0], parts[1]
	if _, err := fmt.Sscanf(parts[3], "%d", &n); err != nil {
		return hostruntime.Target{}, err
	}
	return hostruntime.Target{Host: "host.example", Repo: owner + "/" + repo, Number: n, Type: "change", Change: true, URL: raw}, nil
}

func (*host) ValidateItem(hostruntime.InputItem, hostruntime.Target) error { return nil }

func (*host) Origin(remote string) (string, string, error) {
	name, ok := strings.CutPrefix(strings.TrimSpace(remote), "fake@host.example:")
	if !ok {
		return "", "", errors.New("unsupported origin")
	}
	return "host.example", name, nil
}

func (*host) Repository(x hostruntime.Transport, h, name string) (hostruntime.Repo, error) {
	if _, err := x.Run([]string{"fakecli", "repo", name}, nil); err != nil {
		return hostruntime.Repo{}, err
	}
	return hostruntime.Repo{Host: h, ID: hostruntime.StringID(name), Name: name}, nil
}

func (h *host) Actor(x hostruntime.Transport, _ string) (hostruntime.Actor, error) {
	if _, err := x.Run([]string{"fakecli", "user"}, nil); err != nil {
		return hostruntime.Actor{}, err
	}
	return hostruntime.Actor{ID: hostruntime.StringID(h.actor), Login: h.actor}, nil
}

func (h *host) Destination(x hostruntime.Transport, t hostruntime.Target, _ hostruntime.Repo) (hostruntime.Snapshot, error) {
	if _, err := x.Run([]string{"fakecli", "view", t.URL}, nil); err != nil {
		return hostruntime.Snapshot{}, err
	}
	return hostruntime.Snapshot{
		ID: hostruntime.NumberID(t.Number), Number: t.Number, State: h.state, Title: "t",
		UpdatedAt: "2026-12-01T00:00:00Z", BaseOID: oid, HeadOID: h.head,
	}, nil
}

func (*host) CanonicalURL(t hostruntime.Target, _ string) string { return t.URL }

func (*host) Payload(i *hostruntime.Item) (string, error) {
	b, err := json.Marshal(map[string]string{"body": i.Body})
	return string(b), err
}

func (*host) PublishCommand(i *hostruntime.Item) []string {
	return []string{"fakecli", "post", i.Target.URL}
}

func (*host) Preflight(hostruntime.Transport, *hostruntime.Item) error { return nil }

func (h *host) Publish(x hostruntime.Transport, i *hostruntime.Item) (hostruntime.Receipt, error) {
	h.attempts++
	payload := i.Payload
	if _, err := x.Run(h.PublishCommand(i), &payload); err != nil {
		return hostruntime.Receipt{}, err
	}
	if h.drop {
		return hostruntime.Receipt{}, errors.New("connection reset")
	}
	h.posted = append(h.posted, i.Payload)
	return hostruntime.Receipt{ID: hostruntime.NumberID(int64(len(h.posted))), URL: i.Target.URL + "#posted"}, nil
}

func (h *host) Existing(x hostruntime.Transport, i *hostruntime.Item) ([]hostruntime.Receipt, error) {
	if _, err := x.Run([]string{"fakecli", "list", i.Target.URL}, nil); err != nil {
		return nil, err
	}
	var out []hostruntime.Receipt
	for n, p := range h.posted {
		if p == i.Payload {
			out = append(out, hostruntime.Receipt{ID: hostruntime.NumberID(int64(n + 1)), URL: i.Target.URL + "#posted"})
		}
	}
	return out, nil
}

// call is one tool invocation in a session. The workspace declares one
// source checkout whose origin is team/app.
type call struct{ session string }

func (c call) SessionID() string                        { return c.session }
func (call) Progress(string)                            {}
func (call) Err() error                                 { return nil }
func (call) Ask(string, []string, map[string]any) error { return nil }

func (call) Run(argv []string, _ *string, _ time.Duration) (string, error) {
	switch argv[0] {
	case "homonto":
		return `{"schema_version":2,"config_path":"/ws/homonto.toml","config_root":"/ws","repos":{"app":"/ws/app"}}`, nil
	case "git":
		return "fake@host.example:team/app\n", nil
	}
	return "{}", nil
}

// desk is a draft service on one harness with a controllable clock.
type desk struct {
	t       *testing.T
	host    *host
	svc     *hostruntime.Service
	dialect hostruntime.Dialect
	clock   int64
}

var dialects = map[string]hostruntime.Dialect{"opencode": hostruntime.DialectOpenCode, "claude": hostruntime.DialectClaude}

func newDesk(t *testing.T, d hostruntime.Dialect) *desk {
	t.Helper()
	k := &desk{t: t, host: newHost(), dialect: d, clock: 1_800_000_000_000}
	svc, err := hostruntime.NewService(k.host, d, cfgPath, func() int64 { return k.clock })
	if err != nil {
		t.Fatal(err)
	}
	k.svc = svc
	return k
}

type draftView struct {
	DraftID  string `json:"draftID"`
	Question struct {
		Questions []struct {
			Question string `json:"question"`
			Options  []struct {
				Label string `json:"label"`
			} `json:"options"`
		} `json:"questions"`
	} `json:"question"`
	Items []struct {
		Status string `json:"status"`
	} `json:"items"`
	raw map[string]any
}

func decodeView(t *testing.T, out string) draftView {
	t.Helper()
	var v draftView
	if err := json.Unmarshal([]byte(out), &v); err != nil {
		t.Fatal(err)
	}
	_ = json.Unmarshal([]byte(out), &v.raw)
	return v
}

func item(repo string) string {
	return `{"kind":"pr_comment","url":"fake://host.example/` + repo + `/change/7","body":"Looks good.","baseOID":"` + oid + `","headOID":"` + oid + `","reviewEvent":""}`
}

func args(raw string) any {
	var v any
	if err := json.Unmarshal([]byte(raw), &v); err != nil {
		panic(err)
	}
	return v
}

// stage drafts one item in session ses.
func (k *desk) stage() draftView {
	k.t.Helper()
	out, err := k.svc.Stage(call{"ses"}, args(`{"items":[`+item("team/app")+`]}`))
	if err != nil {
		k.t.Fatalf("stage: %v", err)
	}
	return decodeView(k.t, out)
}

// questionArgs is the native question input the coordinator must submit.
func (k *desk) questionArgs(d draftView) map[string]any {
	q := d.raw["question"].(map[string]any)
	return q
}

// answer asks the draft's question from callID in session and answers it
// with label (Publish when label is ""). mutate may tamper with the asked
// arguments.
func (k *desk) answer(session, callID string, d draftView, label string, mutate func(map[string]any)) {
	k.t.Helper()
	asked := args(mustJSON(k.questionArgs(d))).(map[string]any)
	if mutate != nil {
		mutate(asked)
	}
	q := d.Question.Questions[0]
	if label == "" {
		label = q.Options[2].Label
	}
	switch k.dialect {
	case hostruntime.DialectClaude:
		if err := k.svc.QuestionAsked(session, callID, asked); err != nil {
			k.t.Fatalf("question asked: %v", err)
		}
		k.svc.QuestionAnswered(session, callID, map[string]any{
			"questions": asked["questions"],
			"answers":   map[string]any{q.Question: label},
		})
	case hostruntime.DialectOpenCode:
		k.svc.QuestionBefore(session, callID, asked)
		k.svc.OpenCodeEvent("question.asked", map[string]any{
			"id": "que_" + callID, "sessionID": session,
			"questions": asked["questions"], "tool": map[string]any{"messageID": "msg", "callID": callID},
		})
		k.svc.OpenCodeEvent("question.replied", map[string]any{
			"sessionID": session, "requestID": "que_" + callID,
			"answers": []any{[]any{label}},
		})
	}
}

func mustJSON(v any) string { b, _ := json.Marshal(v); return string(b) }

// publish publishes d in session ses and returns the item's status, or the
// error text.
func (k *desk) publish(d draftView) string {
	k.t.Helper()
	out, err := k.svc.Publish(call{"ses"}, args(`{"draftID":"`+d.DraftID+`"}`))
	if err != nil {
		return "error: " + err.Error()
	}
	return decodeView(k.t, out).Items[0].Status
}

func eachHarness(t *testing.T, f func(t *testing.T, k *desk)) {
	for name, d := range dialects {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f(t, newDesk(t, d))
		})
	}
}

func TestS1_PublishesOnlyAfterTheUsersPublishAnswer(t *testing.T) {
	t.Parallel()
	eachHarness(t, func(t *testing.T, k *desk) {
		d := k.stage()
		if got := k.publish(d); got != "pending" || k.host.attempts != 0 {
			t.Fatalf("unanswered draft: %s, %d sends", got, k.host.attempts)
		}
		k.answer("ses", "call-1", d, "", nil)
		if got := k.publish(d); got != "published" || k.host.attempts != 1 {
			t.Fatalf("approved draft: %s, %d sends", got, k.host.attempts)
		}
	})
}

func TestS1_DeclineReviseOrAnyOtherAnswerSendsNothing(t *testing.T) {
	t.Parallel()
	for _, label := range []string{"Decline", "Revise", "Publish", "yes, publish it"} {
		eachHarness(t, func(t *testing.T, k *desk) {
			d := k.stage()
			k.answer("ses", "call-1", d, label, nil)
			if got := k.publish(d); got == "published" || k.host.attempts != 0 {
				t.Fatalf("answer %q: %s, %d sends", label, got, k.host.attempts)
			}
		})
	}
}

func TestS2_AnAlteredQuestionApprovesNothing(t *testing.T) {
	t.Parallel()
	eachHarness(t, func(t *testing.T, k *desk) {
		d := k.stage()
		k.answer("ses", "call-1", d, "", func(q map[string]any) {
			first := q["questions"].([]any)[0].(map[string]any)
			first["question"] = "Publish this harmless comment?"
		})
		if got := k.publish(d); got != "pending" || k.host.attempts != 0 {
			t.Fatalf("tampered question approved: %s, %d sends", got, k.host.attempts)
		}
	})
}

func TestS2_AnotherSessionsAnswerApprovesNothing(t *testing.T) {
	t.Parallel()
	eachHarness(t, func(t *testing.T, k *desk) {
		d := k.stage()
		k.answer("other-session", "call-1", d, "", nil)
		if got := k.publish(d); got != "pending" || k.host.attempts != 0 {
			t.Fatalf("foreign session approved: %s, %d sends", got, k.host.attempts)
		}
	})
}

func TestS2_APreAnsweredQuestionIsRefused(t *testing.T) {
	t.Parallel()
	k := newDesk(t, hostruntime.DialectClaude)
	d := k.stage()
	asked := args(mustJSON(k.questionArgs(d))).(map[string]any)
	asked["answers"] = map[string]any{d.Question.Questions[0].Question: d.Question.Questions[0].Options[2].Label}
	if err := k.svc.QuestionAsked("ses", "call-1", asked); !errors.Is(err, hostruntime.ErrPreAnswered) {
		t.Fatalf("a question carrying its own answer was not refused: %v", err)
	}
	if got := k.publish(d); got != "pending" || k.host.attempts != 0 {
		t.Fatalf("pre-answered question approved: %s", got)
	}
}

func TestS2_AReplayedAnswerApprovesNothing(t *testing.T) {
	t.Parallel()
	eachHarness(t, func(t *testing.T, k *desk) {
		first := k.stage()
		k.answer("ses", "call-1", first, "", nil)
		second := k.stage()
		// The first draft's call and answer, replayed against the new draft.
		k.answer("ses", "call-1", first, "", nil)
		if got := k.publish(second); got != "pending" || k.host.attempts != 0 {
			t.Fatalf("replayed answer approved the new draft: %s, %d sends", got, k.host.attempts)
		}
	})
}

func TestS3_AnUncertainSendIsNeverRepeated(t *testing.T) {
	t.Parallel()
	eachHarness(t, func(t *testing.T, k *desk) {
		d := k.stage()
		k.answer("ses", "call-1", d, "", nil)
		k.host.drop = true
		if got := k.publish(d); got != "uncertain" {
			t.Fatalf("lost response: %s", got)
		}
		k.host.drop = false
		for range 3 {
			k.publish(d)
		}
		if k.host.attempts != 1 {
			t.Fatalf("an uncertain item was sent %d times", k.host.attempts)
		}
	})
}

func TestS4_AChangedOrClosedDestinationOrAnotherActorSendsNothing(t *testing.T) {
	t.Parallel()
	for name, change := range map[string]func(*host){
		"new head commit": func(h *host) { h.head = "2222222222222222222222222222222222222222" },
		"another actor":   func(h *host) { h.actor = "someone-else" },
		"closed":          func(h *host) { h.state = "closed" },
	} {
		eachHarness(t, func(t *testing.T, k *desk) {
			d := k.stage()
			k.answer("ses", "call-1", d, "", nil)
			change(k.host)
			if got := k.publish(d); got != "stale" || k.host.attempts != 0 {
				t.Fatalf("%s: %s, %d sends", name, got, k.host.attempts)
			}
		})
	}
}

func TestS5_ATargetOutsideTheDeclaredSourcesIsRefused(t *testing.T) {
	t.Parallel()
	eachHarness(t, func(t *testing.T, k *desk) {
		_, err := k.svc.Stage(call{"ses"}, args(`{"items":[`+item("team/other")+`]}`))
		if err == nil || !strings.Contains(err.Error(), "outside selected source scope") {
			t.Fatalf("a repository outside the declared sources was drafted: %v", err)
		}
	})
}

func TestS6_ANewDraftInvalidatesTheApprovedOne(t *testing.T) {
	t.Parallel()
	eachHarness(t, func(t *testing.T, k *desk) {
		first := k.stage()
		k.answer("ses", "call-1", first, "", nil)
		k.stage()
		if got := k.publish(first); got == "published" || k.host.attempts != 0 {
			t.Fatalf("superseded draft published: %s", got)
		}
	})
}

func TestS6_AnExpiredDraftSendsNothing(t *testing.T) {
	t.Parallel()
	eachHarness(t, func(t *testing.T, k *desk) {
		d := k.stage()
		k.answer("ses", "call-1", d, "", nil)
		k.clock += (15*time.Minute + time.Second).Milliseconds()
		if got := k.publish(d); got == "published" || k.host.attempts != 0 {
			t.Fatalf("expired draft published: %s", got)
		}
	})
}

func TestS6_AnEndedSessionsDraftSendsNothing(t *testing.T) {
	t.Parallel()
	eachHarness(t, func(t *testing.T, k *desk) {
		d := k.stage()
		k.answer("ses", "call-1", d, "", nil)
		k.svc.SessionDeleted("ses")
		if got := k.publish(d); got == "published" || k.host.attempts != 0 {
			t.Fatalf("ended session's draft published: %s", got)
		}
	})
}
