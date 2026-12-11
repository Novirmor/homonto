package hostruntime

import (
	"errors"
	"slices"
)

// AskUserQuestion, Claude Code's native question dialog, takes one to four
// questions, so a draft holds at most four items (ADR 0095).
const claudeMaxQuestions = 4

type claudeQuestion struct {
	Question    string   `json:"question"`
	Header      string   `json:"header"`
	Options     []option `json:"options"`
	MultiSelect bool     `json:"multiSelect"`
}

type claudeQuestions struct {
	Questions []claudeQuestion `json:"questions"`
}

// claudeQuestionsOf is the AskUserQuestion input the coordinator must submit
// unchanged for a draft.
func claudeQuestionsOf(d *draft) claudeQuestions {
	out := claudeQuestions{Questions: make([]claudeQuestion, len(d.question.Questions))}
	for n, q := range d.question.Questions {
		out.Questions[n] = claudeQuestion{Question: q.Question, Header: q.Header, Options: q.Options}
	}
	return out
}

// ErrPreAnswered refuses an AskUserQuestion call that carries its own
// answers: only the user may answer a publication question.
var ErrPreAnswered = errors.New("[question_preanswered] AskUserQuestion input must not carry answers or annotations; submit the draft's question arguments unchanged")

// QuestionAsked correlates the coordinator's PreToolUse(AskUserQuestion) with
// the session's current draft. It returns ErrPreAnswered for a call that
// would answer itself, which the hook turns into a denial.
func (s *Service) QuestionAsked(sessionID, toolUseID string, input any) error {
	s.expire()
	in, ok := record(input)
	if !ok {
		return nil
	}
	for _, k := range []string{"answers", "annotations"} {
		if v, has := in[k]; has {
			if m, ok := record(v); !ok || len(m) > 0 {
				return ErrPreAnswered
			}
		}
	}
	if s.disposed || toolUseID == "" || len(toolUseID) > 256 {
		return nil
	}
	sess, d := s.currentDraft(sessionID)
	if sess == nil || sess.deleted || d == nil || d.answered || d.callID != "" || !allPending(d) ||
		s.requests[toolUseID] || len(s.requests) >= maxRequests || !exactJSON(in["questions"], claudeQuestionsOf(d).Questions) {
		return nil
	}
	d.callID, d.requestID = toolUseID, toolUseID
	s.requests[toolUseID] = true
	return nil
}

// QuestionAnswered applies the correlated PostToolUse(AskUserQuestion)
// result: answers keyed by question text. Anything but an exact option label
// declines the item.
func (s *Service) QuestionAnswered(sessionID, toolUseID string, response any) {
	s.expire()
	sess, d := s.currentDraft(sessionID)
	if s.disposed || sess == nil || sess.deleted || d == nil || d.answered || d.requestID == "" || d.requestID != toolUseID {
		return
	}
	d.answered = true
	r, ok := record(response)
	answers, aok := record(r["answers"])
	valid := ok && aok && exactJSON(r["questions"], claudeQuestionsOf(d).Questions)
	for n, i := range d.items {
		q := d.question.Questions[n]
		label, _ := text(answers[q.Question])
		known := valid && slices.ContainsFunc(q.Options, func(o option) bool { return o.Label == label })
		switch {
		case !known || label == "Decline":
			i.Status = "declined"
		case label == "Revise":
			i.Status = "revision-requested"
		default:
			i.Status = "approved"
		}
	}
}

// QuestionFailed declines a draft whose correlated question was rejected or
// failed (PostToolUseFailure).
func (s *Service) QuestionFailed(sessionID, toolUseID string) {
	s.expire()
	sess, d := s.currentDraft(sessionID)
	if s.disposed || sess == nil || d == nil || d.answered || d.requestID == "" || d.requestID != toolUseID {
		return
	}
	d.answered = true
	for _, i := range d.items {
		i.Status = "declined"
	}
}
