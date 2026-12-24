package hostruntime

import (
	"errors"
	"fmt"
	"slices"
)

// openCodeQuestion is one question of OpenCode's question tool.
type openCodeQuestion struct {
	Header   string   `json:"header"`
	Question string   `json:"question"`
	Options  []option `json:"options"`
	Multiple bool     `json:"multiple"`
}

type openCodeQuestions struct {
	Questions []openCodeQuestion `json:"questions"`
}

// openCodeQuestionsOf is the question input the coordinator must submit
// unchanged: every item of the draft in one call.
func openCodeQuestionsOf(d *draft) openCodeQuestions {
	out := openCodeQuestions{Questions: []openCodeQuestion{}}
	for _, q := range d.question.Questions {
		out.Questions = append(out.Questions, openCodeQuestion{Header: q.Header, Question: q.Question, Options: q.Options})
	}
	return out
}

// openCodeFormFields is how OpenCode renders the draft's question as a form.
func openCodeFormFields(d *draft) []map[string]any {
	out := []map[string]any{}
	for n, q := range d.question.Questions {
		options := []map[string]any{}
		for _, o := range q.Options {
			options = append(options, map[string]any{"value": o.Label, "label": o.Label, "description": o.Description})
		}
		out = append(out, map[string]any{
			"key": fmt.Sprintf("q%d", n), "title": q.Header, "description": q.Question,
			"type": "string", "custom": true, "options": options,
		})
	}
	return out
}

// AskError is a permission request the harness refused or could not ask. Code
// is the harness's classified reason ("permission_denied").
type AskError struct {
	Code    string
	Message string
}

func (e *AskError) Error() string { return e.Message }

// PermissionDenied reports whether err is the user's or the harness's
// refusal of a permission request.
func PermissionDenied(err error) bool {
	var ask *AskError
	return errors.As(err, &ask) && ask.Code == "permission_denied"
}

// openCodeDraft is the session's current draft while its single question is
// still open and every item pending.
func (s *Service) openCodeDraft(sessionID string) (*draft, *batch) {
	sess, d := s.currentDraft(sessionID)
	if s.disposed || sess == nil || sess.deleted || d == nil || d.answered || len(d.batches) != 1 || !allPending(d.items) {
		return nil, nil
	}
	return d, d.batches[0]
}

// QuestionBefore correlates the coordinator's OpenCode question call
// (tool.execute.before) with the session's current draft when its arguments
// are exactly the draft's question.
func (s *Service) QuestionBefore(sessionID, callID string, args any) {
	s.expire()
	if callID == "" || len(callID) > 256 {
		return
	}
	d, b := s.openCodeDraft(sessionID)
	if d == nil || b.toolUseID != "" || !exactJSON(args, openCodeQuestionsOf(d)) {
		return
	}
	b.toolUseID = callID
}

// OpenCodeEvent applies one OpenCode bus event to the drafts: the question or
// form request raised by the correlated call, and its answer.
func (s *Service) OpenCodeEvent(kind string, data map[string]any) {
	s.expire()
	switch kind {
	case "server.instance.disposed":
		s.Dispose()
	case "session.deleted":
		id, _ := text(data["sessionID"])
		if info, ok := record(data["info"]); ok {
			id, _ = text(info["id"])
		}
		s.SessionDeleted(id)
	case "form.created":
		s.formCreated(data)
	case "form.replied", "form.cancelled":
		s.formAnswered(kind, data)
	case "question.asked":
		s.questionAsked(data)
	case "question.replied", "question.rejected":
		s.questionAnswered(kind, data)
	}
}

func (s *Service) newRequest(id string) bool {
	return id != "" && len(id) <= 256 && !s.requests[id] && len(s.requests) < maxRequests
}

func (s *Service) formCreated(data map[string]any) {
	form, ok := record(data["form"])
	if !ok {
		return
	}
	sessionID, _ := text(form["sessionID"])
	d, b := s.openCodeDraft(sessionID)
	if d == nil || b.toolUseID == "" || b.requestID != "" {
		return
	}
	id, _ := text(form["id"])
	meta, _ := record(form["metadata"])
	tool, _ := record(meta["tool"])
	message, _ := text(tool["messageID"])
	if !s.newRequest(id) || meta["kind"] != "question" || tool["id"] != b.toolUseID || message == "" ||
		!exactJSON(form["fields"], openCodeFormFields(d)) {
		return
	}
	b.requestID = id
	s.requests[id] = true
}

func (s *Service) formAnswered(kind string, data map[string]any) {
	sessionID, _ := text(data["sessionID"])
	sess, d := s.currentDraft(sessionID)
	if s.disposed || sess == nil || sess.deleted || d == nil || d.answered || len(d.batches) != 1 {
		return
	}
	b := d.batches[0]
	if b.requestID == "" || data["id"] != b.requestID {
		return
	}
	d.settle(b)
	answer, ok := record(data["answer"])
	if kind == "form.cancelled" || !ok || len(answer) != len(d.items) {
		decline(d.items)
		return
	}
	for n, i := range d.items {
		label, _ := text(answer[fmt.Sprintf("q%d", n)])
		switch label {
		case "Revise":
			i.Status = "revision-requested"
		case d.question.Questions[n].Options[2].Label:
			i.Status = "approved"
		default:
			i.Status = "declined"
		}
	}
}

func (s *Service) questionAsked(data map[string]any) {
	sessionID, _ := text(data["sessionID"])
	d, b := s.openCodeDraft(sessionID)
	if d == nil || b.toolUseID == "" || b.requestID != "" {
		return
	}
	id, _ := text(data["id"])
	tool, _ := record(data["tool"])
	message, _ := text(tool["messageID"])
	if !s.newRequest(id) || tool["callID"] != b.toolUseID || message == "" ||
		!exactJSON(data["questions"], openCodeQuestionsOf(d).Questions) {
		return
	}
	b.requestID = id
	s.requests[id] = true
}

func (s *Service) questionAnswered(kind string, data map[string]any) {
	sessionID, _ := text(data["sessionID"])
	d, b := s.openCodeDraft(sessionID)
	if d == nil || b.requestID == "" || data["requestID"] != b.requestID {
		return
	}
	d.settle(b)
	answers, ok := data["answers"].([]any)
	if kind == "question.rejected" || !ok || len(answers) != len(d.items) {
		decline(d.items)
		return
	}
	labels := make([]string, len(answers))
	for n, a := range answers {
		list, ok := a.([]any)
		var label string
		if ok && len(list) == 1 {
			label, _ = text(list[0])
		}
		if !slices.ContainsFunc(d.question.Questions[n].Options, func(o option) bool { return o.Label == label }) {
			decline(d.items)
			return
		}
		labels[n] = label
	}
	for n, i := range d.items {
		switch labels[n] {
		case "Decline":
			i.Status = "declined"
		case "Revise":
			i.Status = "revision-requested"
		default:
			i.Status = "approved"
		}
	}
}

func decline(items []*Item) {
	for _, i := range items {
		i.Status = "declined"
	}
}
