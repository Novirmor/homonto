package hostruntime

import (
	"encoding/json"
	"fmt"
	"testing"
)

// openCodeFixture stages one item with OpenCode's question dialect.
type openCodeFixture struct {
	*fixture
	call     *fakeCall
	draftID  string
	question map[string]any
}

func newOpenCodeFixture(t *testing.T) *openCodeFixture {
	t.Helper()
	f := newFixture(t)
	s, err := NewService(f.p, DialectOpenCode, testConfig, func() int64 { return f.clock })
	if err != nil {
		t.Fatal(err)
	}
	f.s = s
	o := &openCodeFixture{fixture: f, call: &fakeCall{session: "ses"}}
	out, err := s.Stage(o.call, f.args(`{"items":[{"kind":"pr_comment","url":"fake://host.example/team/app/change/7","body":"b","baseOID":"`+fakeOID+`","headOID":"`+fakeOID+`","reviewEvent":""}]}`))
	if err != nil {
		t.Fatal(err)
	}
	var v struct {
		DraftID  string         `json:"draftID"`
		Question map[string]any `json:"question"`
	}
	if err := json.Unmarshal([]byte(out), &v); err != nil {
		t.Fatal(err)
	}
	o.draftID, o.question = v.DraftID, f.args(marshal(v.Question, false)).(map[string]any)
	return o
}

func (o *openCodeFixture) questions() []any { return o.question["questions"].([]any) }

func (o *openCodeFixture) label(n int) string {
	return o.questions()[0].(map[string]any)["options"].([]any)[n].(map[string]any)["label"].(string)
}

func (o *openCodeFixture) asked(mutate func(map[string]any)) {
	o.s.QuestionBefore("ses", "call-1", o.question)
	data := map[string]any{"id": "que_1", "sessionID": "ses", "questions": o.questions(),
		"tool": map[string]any{"messageID": "msg", "callID": "call-1"}}
	if mutate != nil {
		mutate(data)
	}
	o.s.OpenCodeEvent("question.asked", data)
}

func (o *openCodeFixture) replied(label string) {
	o.s.OpenCodeEvent("question.replied", map[string]any{"sessionID": "ses", "requestID": "que_1", "answers": []any{[]any{label}}})
}

func (o *openCodeFixture) form(mutate func(map[string]any)) {
	o.s.QuestionBefore("ses", "call-v2", o.question)
	fields := []any{}
	for _, f := range openCodeFormFields(o.s.drafts[o.draftID]) {
		fields = append(fields, o.args(marshal(f, false)))
	}
	form := map[string]any{"id": "frm_1", "sessionID": "ses", "fields": fields,
		"metadata": map[string]any{"kind": "question", "tool": map[string]any{"messageID": "msg", "id": "call-v2"}}}
	if mutate != nil {
		mutate(form)
	}
	o.s.OpenCodeEvent("form.created", map[string]any{"form": form})
}

func (o *openCodeFixture) status() string {
	o.t.Helper()
	out, err := o.s.Status(o.call, o.args(`{"draftID":"`+o.draftID+`"}`))
	if err != nil {
		o.t.Fatal(err)
	}
	var v view
	if err := json.Unmarshal([]byte(out), &v); err != nil {
		o.t.Fatal(err)
	}
	return v.Items[0].Status
}

func TestOpenCodeQuestionApprovesOnlyTheCorrelatedAnswer(t *testing.T) {
	o := newOpenCodeFixture(t)
	if o.questions()[0].(map[string]any)["multiple"] != false {
		t.Fatalf("question: %v", o.question)
	}
	// A permission reply with the question's id is not an answer.
	o.s.OpenCodeEvent("permission.replied", map[string]any{"sessionID": "ses", "requestID": "que_1", "reply": "always"})
	o.asked(nil)
	if o.status() != "pending" {
		t.Fatal("asked is not answered")
	}
	o.replied(o.label(2))
	if got := o.status(); got != "approved" {
		t.Fatalf("status: %s", got)
	}
}

func TestOpenCodeQuestionAnswersMapToStatuses(t *testing.T) {
	for label, want := range map[string]string{"Decline": "declined", "Revise": "revision-requested", "unrecognized": "declined"} {
		o := newOpenCodeFixture(t)
		o.asked(nil)
		o.replied(label)
		if got := o.status(); got != want {
			t.Fatalf("%s: status %s, want %s", label, got, want)
		}
	}
	o := newOpenCodeFixture(t)
	o.asked(nil)
	o.s.OpenCodeEvent("question.rejected", map[string]any{"sessionID": "ses", "requestID": "que_1"})
	if got := o.status(); got != "declined" {
		t.Fatalf("rejected: %s", got)
	}
}

func TestOpenCodeQuestionIgnoresTamperedEvents(t *testing.T) {
	for n, mutate := range []func(map[string]any){
		func(d map[string]any) { d["sessionID"] = "other" },
		func(d map[string]any) { d["tool"] = map[string]any{"messageID": "msg", "callID": "other"} },
		func(d map[string]any) {
			q := d["questions"].([]any)[0].(map[string]any)
			d["questions"] = []any{map[string]any{"header": q["header"], "question": "Approve?", "options": q["options"], "multiple": false}}
		},
	} {
		o := newOpenCodeFixture(t)
		o.asked(mutate)
		o.replied(o.label(2))
		if got := o.status(); got != "pending" {
			t.Fatalf("case %d: status %s", n, got)
		}
	}
	// A question call whose arguments differ never correlates.
	o := newOpenCodeFixture(t)
	o.s.QuestionBefore("ses", "call-1", map[string]any{"questions": []any{}})
	o.s.OpenCodeEvent("question.asked", map[string]any{"id": "que_1", "sessionID": "ses", "questions": o.questions(),
		"tool": map[string]any{"messageID": "msg", "callID": "call-1"}})
	o.replied(o.label(2))
	if got := o.status(); got != "pending" {
		t.Fatalf("uncorrelated call: %s", got)
	}
}

func TestOpenCodeFormApprovesOnlyItsOwnForm(t *testing.T) {
	o := newOpenCodeFixture(t)
	o.form(nil)
	o.s.OpenCodeEvent("form.replied", map[string]any{"id": "frm_1", "sessionID": "ses", "answer": map[string]any{"q0": o.label(2)}})
	if got := o.status(); got != "approved" {
		t.Fatalf("form: %s", got)
	}
	for n, mutate := range []func(map[string]any){
		func(f map[string]any) { f["sessionID"] = "other" },
		func(f map[string]any) { f["fields"].([]any)[0].(map[string]any)["description"] = "tampered" },
		func(f map[string]any) {
			f["metadata"] = map[string]any{"kind": "question", "tool": map[string]any{"messageID": "msg", "id": "other"}}
		},
	} {
		o := newOpenCodeFixture(t)
		o.form(mutate)
		o.s.OpenCodeEvent("form.replied", map[string]any{"id": "frm_1", "sessionID": "ses", "answer": map[string]any{"q0": o.label(2)}})
		if got := o.status(); got != "pending" {
			t.Fatalf("tampered form %d: %s", n, got)
		}
	}
	o = newOpenCodeFixture(t)
	o.form(nil)
	o.s.OpenCodeEvent("form.cancelled", map[string]any{"id": "frm_1", "sessionID": "ses"})
	if got := o.status(); got != "declined" {
		t.Fatalf("cancelled form: %s", got)
	}
}

func TestOpenCodeSessionDeletionInvalidatesDrafts(t *testing.T) {
	o := newOpenCodeFixture(t)
	o.s.OpenCodeEvent("session.deleted", map[string]any{"info": map[string]any{"id": "ses"}})
	_, err := o.s.Status(o.call, o.args(`{"draftID":"`+o.draftID+`"}`))
	if err == nil || fmt.Sprint(err)[:17] != "[session_deleted]" {
		t.Fatalf("status after deletion: %v", err)
	}
	if got := o.s.DraftContext("ses"); got != "Fake drafts: disposed" {
		t.Fatalf("draft context: %s", got)
	}
}
