package hostruntime

import (
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"testing"
	"time"
)

// fakeProvider is a host with one repository whose destination state the test
// controls. It proves the lifecycle is host-neutral: nothing here is GitHub.
type fakeProvider struct {
	head      string
	state     string
	actor     string
	posted    []string // payloads that reached the host
	lose      bool     // record the publication but fail the response
	drop      bool     // fail without recording it
	duplicate bool     // report two matching remote records
}

const fakeOID = "1111111111111111111111111111111111111111"

func (*fakeProvider) ID() string    { return "fake" }
func (*fakeProvider) Label() string { return "Fake" }
func (*fakeProvider) CLI() []string { return []string{"fakecli"} }

func (*fakeProvider) ParseTarget(raw string) (Target, error) {
	var n int64
	if _, err := fmt.Sscanf(raw, "fake://host.example/team/app/change/%d", &n); err == nil {
		return Target{Host: "host.example", Repo: "team/app", Number: n, Type: "change", Change: true, URL: raw}, nil
	}
	if _, err := fmt.Sscanf(raw, "fake://host.example/team/app/issue/%d", &n); err == nil {
		return Target{Host: "host.example", Repo: "team/app", Number: n, Type: "issue", URL: raw}, nil
	}
	return Target{}, errors.New("expected a fake URL")
}

func (*fakeProvider) ValidateItem(in InputItem, t Target) error {
	if in.Kind == KindIssueComment {
		return check(!t.Change && in.BaseOID == "" && in.HeadOID == "", "issue fields must be empty")
	}
	return check(t.Change && isOID(in.BaseOID) && isOID(in.HeadOID), "PR requires reviewed base/head OIDs")
}

func (*fakeProvider) Origin(remote string) (string, string, error) {
	if strings.TrimSpace(remote) != "fake@host.example:team/app" {
		return "", "", errors.New("unsupported origin URL")
	}
	return "host.example", "team/app", nil
}

func (f *fakeProvider) Repository(x Transport, host, name string) (Repo, error) {
	if _, err := x.Run([]string{"fakecli", "repo", name}, nil); err != nil {
		return Repo{}, err
	}
	return Repo{Host: host, ID: StringID("{repo-uuid}"), Name: "team/app"}, nil
}

func (f *fakeProvider) Actor(x Transport, host string) (Actor, error) {
	if _, err := x.Run([]string{"fakecli", "user"}, nil); err != nil {
		return Actor{}, err
	}
	return Actor{ID: StringID(f.actor), Login: f.actor}, nil
}

func (f *fakeProvider) Destination(x Transport, t Target, r Repo) (Snapshot, error) {
	if _, err := x.Run([]string{"fakecli", "view", t.URL}, nil); err != nil {
		return Snapshot{}, err
	}
	s := Snapshot{ID: NumberID(t.Number), Number: t.Number, State: f.state, Title: "t", UpdatedAt: "2026-11-02T00:00:00Z"}
	if t.Change {
		s.BaseOID, s.HeadOID = fakeOID, f.head
	}
	return s, nil
}

func (*fakeProvider) CanonicalURL(t Target, repo string) string { return t.URL }

func (*fakeProvider) Payload(i *Item) (string, error) {
	return marshal(map[string]string{"body": i.Body}, false), nil
}

func (*fakeProvider) Preflight(Transport, *Item) error { return nil }

func (*fakeProvider) PublishCommand(i *Item) []string {
	return []string{"fakecli", "post", i.Target.URL}
}

func (f *fakeProvider) Publish(x Transport, i *Item) (Receipt, error) {
	payload := i.Payload
	if _, err := x.Run(f.PublishCommand(i), &payload); err != nil {
		return Receipt{}, err
	}
	if !f.drop {
		f.posted = append(f.posted, i.Payload)
	}
	if f.lose || f.drop {
		return Receipt{}, errors.New("connection reset")
	}
	return Receipt{ID: NumberID(int64(len(f.posted))), URL: fmt.Sprintf("%s#%d", i.Target.URL, len(f.posted))}, nil
}

func (f *fakeProvider) Existing(x Transport, i *Item) ([]Receipt, error) {
	if _, err := x.Run([]string{"fakecli", "list", i.Target.URL}, nil); err != nil {
		return nil, err
	}
	var out []Receipt
	for n, p := range f.posted {
		if p == i.Payload {
			out = append(out, Receipt{ID: NumberID(int64(n + 1)), URL: fmt.Sprintf("%s#%d", i.Target.URL, n+1)})
		}
	}
	if f.duplicate && len(out) == 1 {
		out = append(out, Receipt{ID: NumberID(99), URL: i.Target.URL + "#99"})
	}
	return out, nil
}

// fakeCall answers commands like `homonto workspace inspect` and `git remote`
// and records permission requests.
type fakeCall struct {
	session string
	asks    []string
	deny    bool
	aborted bool
}

func (c *fakeCall) SessionID() string { return c.session }
func (c *fakeCall) Progress(string)   {}
func (c *fakeCall) Err() error {
	if c.aborted {
		return errCancelled
	}
	return nil
}

func (c *fakeCall) Ask(permission string, _ []string, _ map[string]any) error {
	c.asks = append(c.asks, permission)
	if c.deny && permission == "bash" {
		return errors.New("denied")
	}
	return nil
}

func (c *fakeCall) Run(argv []string, _ *string, _ time.Duration) (string, error) {
	switch argv[0] {
	case "homonto":
		return `{"schema_version":2,"config_path":"/ws/homonto.toml","config_root":"/ws","repos":{"app":"/ws/app"}}`, nil
	case "git":
		return "fake@host.example:team/app\n", nil
	}
	return "{}", nil
}

type fixture struct {
	t     *testing.T
	p     *fakeProvider
	s     *Service
	clock int64
	calls int
}

func newFixture(t *testing.T) *fixture {
	f := &fixture{t: t, p: &fakeProvider{head: fakeOID, state: "open", actor: "me"}, clock: 1_700_000_000_000}
	s, err := NewService(f.p, DialectClaude, "/ws/homonto.toml", func() int64 { return f.clock })
	if err != nil {
		t.Fatal(err)
	}
	f.s = s
	return f
}

type view struct {
	DraftID string `json:"draftID"`
	Items   []struct {
		Status  string                `json:"status"`
		Reason  string                `json:"reason"`
		Receipt *struct{ URL string } `json:"receipt"`
	} `json:"items"`
	Question claudeQuestions   `json:"question"`
	Batches  []claudeQuestions `json:"questionBatches"`
}

func (f *fixture) args(raw string) any {
	v, err := decode(raw)
	if err != nil {
		f.t.Fatal(err)
	}
	return v
}

func (f *fixture) stage(c *fakeCall, items ...string) view {
	f.t.Helper()
	out, err := f.s.Stage(c, f.args(`{"items":[`+strings.Join(items, ",")+`]}`))
	if err != nil {
		f.t.Fatalf("stage: %v", err)
	}
	var v view
	if err := json.Unmarshal([]byte(out), &v); err != nil {
		f.t.Fatal(err)
	}
	return v
}

func (f *fixture) publishView(c *fakeCall, d view) view {
	f.t.Helper()
	out, err := f.s.Publish(c, f.args(`{"draftID":"`+d.DraftID+`"}`))
	if err != nil {
		f.t.Fatalf("publish: %v", err)
	}
	var v view
	if err := json.Unmarshal([]byte(out), &v); err != nil {
		f.t.Fatal(err)
	}
	return v
}

func (f *fixture) publish(c *fakeCall, d view) []string {
	f.t.Helper()
	v := f.publishView(c, d)
	statuses := make([]string, len(v.Items))
	for n, i := range v.Items {
		statuses[n] = i.Status
	}
	return statuses
}

// answerBatch delivers an AskUserQuestion result for toolUseID; labels
// default to each item's Publish option.
func (f *fixture) answerBatch(q claudeQuestions, toolUseID string, labels ...string) {
	answers := map[string]any{}
	for n, item := range q.Questions {
		label := item.Options[2].Label
		if n < len(labels) {
			label = labels[n]
		}
		answers[item.Question] = label
	}
	f.s.QuestionAnswered("s1", toolUseID, f.args(marshal(map[string]any{"questions": q.Questions, "answers": answers, "annotations": map[string]any{}}, false)))
}

func (f *fixture) answer(d view, toolUseID string, labels ...string) {
	f.answerBatch(d.Question, toolUseID, labels...)
}

// approve drives the native question flow for every batch: correlate the
// call, then answer. labels run across batches in item order.
func (f *fixture) approve(d view, labels ...string) {
	batches := d.Batches
	if len(batches) == 0 {
		batches = []claudeQuestions{d.Question}
	}
	for _, q := range batches {
		f.calls++
		id := fmt.Sprintf("toolu_%d", f.calls)
		if err := f.s.QuestionAsked("s1", id, f.args(marshal(q, false))); err != nil {
			f.t.Fatal(err)
		}
		var mine []string
		if len(labels) > 0 {
			mine = labels[:min(len(q.Questions), len(labels))]
			labels = labels[len(mine):]
		}
		f.answerBatch(q, id, mine...)
	}
}

const (
	issueItem  = `{"kind":"issue_comment","url":"fake://host.example/team/app/issue/1","body":"Findings.","baseOID":"","headOID":"","reviewEvent":""}`
	changeItem = `{"kind":"pr_comment","url":"fake://host.example/team/app/change/2","body":"Summary.","baseOID":"` + fakeOID + `","headOID":"` + fakeOID + `","reviewEvent":""}`
)

func TestApprovalGatesPublication(t *testing.T) {
	f := newFixture(t)
	c := &fakeCall{session: "s1"}
	d := f.stage(c, issueItem)
	if got := f.publish(c, d); got[0] != "pending" || len(f.p.posted) != 0 {
		t.Fatalf("unapproved draft published: %v %v", got, f.p.posted)
	}
	f.approve(d)
	if got := f.publish(c, d); got[0] != "published" || len(f.p.posted) != 1 {
		t.Fatalf("approved draft: %v %v", got, f.p.posted)
	}
	if got := f.publish(c, d); got[0] != "published" || len(f.p.posted) != 1 {
		t.Fatalf("republish must be a no-op: %v %v", got, f.p.posted)
	}
	if strings.Join(c.asks, ",") != "homonto_fake_read,bash" {
		t.Fatalf("permissions = %v, want the provider's read permission then the publication command", c.asks)
	}
}

func TestPublishReportsOutcomesWithoutRepeatingThePreview(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	c := &fakeCall{session: "s1"}
	d := f.stage(c, issueItem, changeItem)
	f.approve(d, d.Question.Questions[0].Options[2].Label, "Decline")
	args := map[string]any{"draftID": d.DraftID}
	for range 2 { // The no-op retry must be just as concise as the first send.
		out, err := f.s.Publish(c, args)
		if err != nil {
			t.Fatal(err)
		}
		var result view
		if err := json.Unmarshal([]byte(out), &result); err != nil {
			t.Fatal(err)
		}
		if len(result.Question.Questions) != 0 || len(result.Batches) != 0 || strings.Contains(out, `"body"`) {
			t.Fatalf("publish repeated the preview: %s", out)
		}
		if len(result.Items) != 2 || result.Items[0].Status != "published" || result.Items[0].Receipt == nil ||
			result.Items[0].Receipt.URL != "fake://host.example/team/app/issue/1#1" ||
			result.Items[1].Status != "declined" || result.Items[1].Receipt != nil {
			t.Fatalf("missing or misleading publication outcome: %s", out)
		}
	}
	status, err := f.s.Status(c, args)
	if err != nil || !strings.Contains(status, `"body":"Findings."`) || !strings.Contains(status, `"questionBatches"`) {
		t.Fatalf("status lost the full preview: %s (%v)", status, err)
	}
}

func TestUncertainSendIsReconciledNeverResent(t *testing.T) {
	t.Run("lost response is found", func(t *testing.T) {
		f := newFixture(t)
		c := &fakeCall{session: "s1"}
		d := f.stage(c, issueItem)
		f.approve(d)
		f.p.lose = true
		if got := f.publish(c, d); got[0] != "published" || len(f.p.posted) != 1 {
			t.Fatalf("lost response: %v %v", got, f.p.posted)
		}
	})
	t.Run("lost publication stays uncertain", func(t *testing.T) {
		f := newFixture(t)
		c := &fakeCall{session: "s1"}
		d := f.stage(c, issueItem)
		f.approve(d)
		f.p.drop = true
		if got := f.publish(c, d); got[0] != "uncertain" {
			t.Fatalf("lost publication: %v", got)
		}
		f.p.drop = false
		if got := f.publish(c, d); got[0] != "uncertain" || len(f.p.posted) != 0 {
			t.Fatalf("uncertain item resent: %v %v", got, f.p.posted)
		}
		if _, err := f.s.Stage(c, f.args(`{"items":[`+issueItem+`]}`)); err == nil || !strings.Contains(err.Error(), "uncertain") {
			t.Fatalf("staging over an uncertain item = %v, want refusal", err)
		}
	})
	t.Run("ambiguous match stays uncertain", func(t *testing.T) {
		f := newFixture(t)
		c := &fakeCall{session: "s1"}
		d := f.stage(c, issueItem)
		f.approve(d)
		f.p.posted = []string{`{"body":"Findings."}`}
		f.p.duplicate = true
		if got := f.publish(c, d); got[0] != "uncertain" {
			t.Fatalf("two remote matches: %v", got)
		}
	})
}

func TestStagePrunesExpiredDraftsAndPreservesSessionOrder(t *testing.T) {
	f := newFixture(t)
	a, b := &fakeCall{session: "a"}, &fakeCall{session: "b"}
	expired := f.stage(a, issueItem)
	f.stage(a, issueItem)
	f.clock++
	first := f.stage(a, issueItem)
	other := f.stage(b, issueItem)
	f.clock += ttl.Milliseconds() - 1
	last := f.stage(a, issueItem)

	var context struct {
		Drafts []view `json:"drafts"`
	}
	if err := json.Unmarshal([]byte(f.s.DraftContext("a")), &context); err != nil {
		t.Fatal(err)
	}
	ds := context.Drafts
	if len(ds) != 2 || ds[0].DraftID != first.DraftID || ds[1].DraftID != last.DraftID {
		t.Fatalf("want surviving drafts in staging order, got %+v", ds)
	}
	if ds[0].Items[0].Status != "invalidated" || ds[1].Items[0].Status != "pending" {
		t.Fatalf("unexpected draft states: %+v", ds)
	}
	if _, err := f.s.Status(a, map[string]any{"draftID": expired.DraftID}); err == nil || !strings.Contains(err.Error(), "unknown draft") {
		t.Fatalf("expired draft lookup: %v", err)
	}
	if _, err := f.s.Status(b, map[string]any{"draftID": other.DraftID}); err != nil {
		t.Fatalf("other session lost its draft: %v", err)
	}
}

func TestDeniedPermissionAndSessionLifecycle(t *testing.T) {
	f := newFixture(t)
	c := &fakeCall{session: "s1"}
	d := f.stage(c, issueItem)
	f.approve(d)
	denied := &fakeCall{session: "s1", deny: true}
	v := f.publishView(denied, d)
	if v.Items[0].Status != "blocked" || len(f.p.posted) != 0 ||
		v.Items[0].Reason != "Publication stopped while requesting host permission; nothing sent. Resolve the blocker before creating a new draft." {
		t.Fatalf("denied permission: %+v", v.Items[0])
	}

	d = f.stage(c, issueItem)
	f.approve(d)
	f.s.SessionDeleted("s1")
	if _, err := f.s.Publish(c, f.args(`{"draftID":"`+d.DraftID+`"}`)); err == nil || !strings.Contains(err.Error(), "[session_deleted]") {
		t.Fatalf("publish after session end = %v", err)
	}
	if _, err := f.s.Status(&fakeCall{session: "s2"}, f.args(`{"draftID":"`+d.DraftID+`"}`)); err == nil || !strings.Contains(err.Error(), "unknown draft") {
		t.Fatalf("another session read the draft: %v", err)
	}
	f.s.Dispose()
	if _, err := f.s.Status(&fakeCall{session: "s2"}, f.args(`{"draftID":"x"}`)); err == nil || !strings.Contains(err.Error(), "[runtime_disposed] Fake runtime disposed") {
		t.Fatalf("disposed service = %v", err)
	}
	if _, err := f.s.Stage(&fakeCall{session: "s3", aborted: true}, f.args(`{"items":[`+issueItem+`]}`)); err == nil || !strings.Contains(err.Error(), "[invocation_cancelled]") {
		t.Fatalf("aborted call = %v", err)
	}
}

// issueComment is one comment on the fixture issue with body.
func issueComment(body string) string {
	return marshal(InputItem{Kind: KindIssueComment, URL: "fake://host.example/team/app/issue/1", Body: body}, false)
}

// What the dialog shows is what is sent: each item's own destination, staged
// text and reviewed commits, with nothing invisible and no text shared by two
// items, because an answer is keyed by the question it answers.
func TestApprovalShowsTheStagedText(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	c := &fakeCall{session: "s1"}
	body := "### Zażółć\n\n- `a < b` & \"quoted\"\n- C:\\src\n"
	review := InputItem{
		Kind: KindPRReview, URL: "fake://host.example/team/app/change/2",
		Body: body, BaseOID: fakeOID, HeadOID: fakeOID, ReviewEvent: EventRequestChanges,
	}
	const issue = "fake://host.example/team/app/issue/1"
	followUp := issueComment("Follow-up.")
	d := f.stage(c, issueItem, followUp, marshal(review, false))
	for n, want := range [][]string{{issue, "Findings."}, {issue, "Follow-up."}, {review.URL, body, fakeOID}} {
		text := d.Question.Questions[n].Question
		for _, part := range want {
			if !strings.Contains(text, part) {
				t.Errorf("approval %d omits %q: %q", n, part, text)
			}
		}
		if strings.ContainsFunc(text, hidden) {
			t.Errorf("approval %d carries an invisible character: %q", n, text)
		}
		for m := range n {
			if d.Question.Questions[m].Question == text {
				t.Errorf("approvals %d and %d share one text", m, n)
			}
		}
	}
	for n, other := range []string{"Follow-up.", "Findings."} {
		if text := d.Question.Questions[n].Question; strings.Contains(text, other) {
			t.Errorf("approval %d shows another item's text: %q", n, text)
		}
	}
}

func TestApprovalEscapesInvisibleCharactersWithoutChangingThePayload(t *testing.T) {
	t.Parallel()
	for name, raw := range map[string]string{
		"terminal controls and a bidi override": "before\x1b[2J\rafter\u202e",
		"zero-width space and word joiner":      "approve\u200b now\u2060",
		"byte-order mark":                       "\ufeffapproved",
		"tag characters":                        "ok\U000E0061\U000E0062",
	} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			c := &fakeCall{session: "s1"}
			d := f.stage(c, issueComment(raw))
			text := d.Question.Questions[0].Question
			if !strings.HasSuffix(text, strconv.Quote(raw)) || strings.Contains(text, raw) {
				t.Fatalf("unsafe preview: %q", text)
			}
			f.approve(d)
			if got := f.publish(c, d); got[0] != "published" || f.args(f.p.posted[0]).(map[string]any)["body"] != raw {
				t.Fatalf("payload changed: %v", f.p.posted)
			}
		})
	}
}

// ZWNJ and ZWJ carry meaning in several scripts and emoji sequences.
func TestApprovalKeepsJoinersReadable(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	c := &fakeCall{session: "s1"}
	const raw = "می\u200cرویم 👩\u200d💻"
	d := f.stage(c, issueComment(raw))
	if text := d.Question.Questions[0].Question; !strings.Contains(text, raw) {
		t.Fatalf("readable text was escaped: %q", text)
	}
}

func TestQuestionApprovesOnlyTheCorrelatedCall(t *testing.T) {
	f := newFixture(t)
	c := &fakeCall{session: "s1"}
	d := f.stage(c, issueItem)
	q := d.Question.Questions[0]
	if q.Header != "Fake 1" || q.MultiSelect || len(q.Options) != 3 {
		t.Fatalf("AskUserQuestion arguments: %+v", d.Question)
	}
	// An answer for a call that never correlated approves nothing.
	f.answer(d, "toolu_unbound")
	if got := f.publish(c, d); got[0] != "pending" {
		t.Fatalf("uncorrelated answer approved: %v", got)
	}
	// The model may not answer its own question.
	pre := f.args(marshal(map[string]any{"questions": d.Question.Questions, "answers": map[string]any{q.Question: q.Options[2].Label}}, false))
	if err := f.s.QuestionAsked("s1", "toolu_a", pre); !errors.Is(err, ErrPreAnswered) {
		t.Fatalf("pre-answered question not refused: %v", err)
	}
	// A tampered question does not correlate.
	tampered := marshal(map[string]any{"questions": []claudeQuestion{{Question: "Approve?", Header: q.Header, Options: q.Options}}}, false)
	if err := f.s.QuestionAsked("s1", "toolu_b", f.args(tampered)); err != nil {
		t.Fatal(err)
	}
	f.answer(d, "toolu_b")
	if got := f.publish(c, d); got[0] != "pending" {
		t.Fatalf("tampered question approved: %v", got)
	}
	if err := f.s.QuestionAsked("s1", "toolu_c", f.args(marshal(d.Question, false))); err != nil {
		t.Fatal(err)
	}
	f.answer(d, "toolu_c")
	if got := f.publish(c, d); got[0] != "published" || len(f.p.posted) != 1 {
		t.Fatalf("approved draft: %v %v", got, f.p.posted)
	}
}

func TestQuestionFreeTextFailureAndLimits(t *testing.T) {
	f := newFixture(t)
	c := &fakeCall{session: "s1"}
	d := f.stage(c, issueItem, changeItem)
	f.approve(d, "looks fine to me", "Revise")
	if got := f.publish(c, d); strings.Join(got, ",") != "declined,revision-requested" {
		t.Fatalf("free text must decline: %v", got)
	}
	d = f.stage(c, issueItem)
	_ = f.s.QuestionAsked("s1", "toolu_x", f.args(marshal(d.Question, false)))
	f.s.QuestionFailed("s1", "toolu_x")
	if got := f.publish(c, d); got[0] != "declined" {
		t.Fatalf("rejected dialog must decline: %v", got)
	}
	eleven := strings.Repeat(issueItem+",", 10) + issueItem
	if _, err := f.s.Stage(c, f.args(`{"items":[`+eleven+`]}`)); err == nil || !strings.Contains(err.Error(), "1–10 items") {
		t.Fatalf("a draft above ten items: %v", err)
	}
}

// A draft above four items is asked in batches of at most four questions;
// each batch approves only its own items, and only through its own call.
func TestLargeDraftsAreAskedInBatches(t *testing.T) {
	f := newFixture(t)
	c := &fakeCall{session: "s1"}
	var items []string
	for n := 1; n <= 6; n++ {
		items = append(items, strings.Replace(issueItem, "Findings.", fmt.Sprintf("Finding %d.", n), 1))
	}
	d := f.stage(c, items...)
	if len(d.Batches) != 2 || len(d.Batches[0].Questions) != 4 || len(d.Batches[1].Questions) != 2 || d.Batches[1].Questions[0].Header != "Fake 5" {
		t.Fatalf("batches: %+v", d.Batches)
	}
	// Answering the second batch through a call bound to the first does nothing.
	if err := f.s.QuestionAsked("s1", "toolu_first", f.args(marshal(d.Batches[0], false))); err != nil {
		t.Fatal(err)
	}
	f.answerBatch(d.Batches[1], "toolu_first")
	if got := f.publish(c, d); strings.Join(got, ",") != "declined,declined,declined,declined,pending,pending" {
		t.Fatalf("a mismatched answer must decline only its own batch: %v", got)
	}
	if err := f.s.QuestionAsked("s1", "toolu_second", f.args(marshal(d.Batches[1], false))); err != nil {
		t.Fatal(err)
	}
	f.answerBatch(d.Batches[1], "toolu_second", d.Batches[1].Questions[0].Options[2].Label, "Revise")
	if got := f.publish(c, d); strings.Join(got, ",") != "declined,declined,declined,declined,published,revision-requested" || len(f.p.posted) != 1 {
		t.Fatalf("second batch: %v %v", got, f.p.posted)
	}
}
