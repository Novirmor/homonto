package hostruntime

import (
	"crypto/sha256"
	"fmt"
	"strings"
)

// The marker ties one native question to a pending assignment. A reply is
// evidence of interaction, not a decision about scope or permission.
func recoveryRequest(request string) string {
	return fmt.Sprintf("%x", sha256.Sum256([]byte(request)))
}

func singleQuestion(input any, key, field string) string {
	list, _ := fieldOf(input, key).([]any)
	if len(list) != 1 {
		return ""
	}
	q, _ := text(fieldOf(list[0], field))
	return q
}

func (s *safeguard) asked(session, request, question string) {
	if !strings.HasPrefix(question, "[SF-") || !validID(request) || !validID(session) ||
		len(question) > 4096 {
		return
	}
	ledger, err := s.load(session)
	if err != nil {
		return
	}
	digest := recoveryRequest(request)
	for _, pending := range ledger {
		if pending.Request == digest {
			return
		}
	}
	for id, attempt := range ledger {
		if attempt.Phase == "waiting" && strings.HasPrefix(question, "[SF-"+attempt.Marker+"] ") {
			attempt.Request = digest
			// A lost binding leaves the reservation waiting, never eligible.
			_, _ = s.update(session, id, "bind", attempt)
			return
		}
	}
}

func (s *safeguard) answered(session, request, answer string) {
	if !validID(session) || !validID(request) {
		return
	}
	ledger, err := s.load(session)
	if err != nil {
		return
	}
	action := "reply"
	if strings.TrimSpace(answer) == "" || strings.EqualFold(strings.TrimSpace(answer), "Stop") {
		action = "dismiss"
	}
	digest := recoveryRequest(request)
	for id, attempt := range ledger {
		if attempt.Phase == "waiting" && attempt.Request == digest {
			_, _ = s.update(session, id, action, attempt)
			return
		}
	}
}

func (s *safeguard) hook(ev HookEvent, session string, input, response any) {
	if ev.AgentID != "" {
		return
	}
	switch ev.Event {
	case "PreToolUse":
		if fieldOf(input, "answers") == nil && fieldOf(input, "annotations") == nil {
			s.asked(session, ev.ToolUseID, singleQuestion(input, "questions", "question"))
		}
	case "PostToolUse", "PostToolUseFailure":
		var answer string
		if ev.Event == "PostToolUse" {
			question := singleQuestion(input, "questions", "question")
			answer, _ = text(fieldOf(fieldOf(response, "answers"), question))
		}
		s.answered(session, ev.ToolUseID, answer)
	}
}

func (s *safeguard) openCodeEvent(kind string, data map[string]any) {
	session, _ := text(data["sessionID"])
	id, _ := text(data["id"])
	switch kind {
	case "form.created":
		form := data["form"]
		meta := fieldOf(form, "metadata")
		if fieldOf(meta, "kind") == "question" {
			session, _ = text(fieldOf(form, "sessionID"))
			id, _ = text(fieldOf(form, "id"))
			s.asked(session, id, singleQuestion(form, "fields", "description"))
		}
	case "form.replied", "form.cancelled":
		var answer string
		if kind == "form.replied" {
			answer, _ = text(fieldOf(data["answer"], "q0"))
		}
		s.answered(session, id, answer)
	case "question.asked":
		s.asked(session, id, singleQuestion(data, "questions", "question"))
	case "question.replied", "question.rejected":
		request, _ := text(data["requestID"])
		var answer string
		if answers, ok := data["answers"].([]any); kind == "question.replied" && ok && len(answers) == 1 {
			if first, ok := answers[0].([]any); ok && len(first) == 1 {
				answer, _ = text(first[0])
			}
		}
		s.answered(session, request, answer)
	}
}
