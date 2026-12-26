package hostruntime

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode"
)

// hidden reports a character the reader cannot see. A body carrying one
// would reach the person approving it as something other than what it prints
// as. ZWNJ and ZWJ stay readable: several scripts and emoji sequences need them.
func hidden(r rune) bool {
	switch {
	case unicode.IsControl(r) && r != '\n' && r != '\t':
		return true
	case unicode.Is(unicode.Bidi_Control, r), r == '\u200b', r == '\u2060', r == '\ufeff':
		return true
	case r >= '\U000E0000' && r <= '\U000E007F': // tag characters
		return true
	}
	return false
}

// approvalText is shown verbatim by the native question dialogs. The staged
// body already includes the reviewed commits; keep its Markdown and line breaks.
func approvalText(i *Item, number, total int) string {
	action := "issue comment"
	switch i.Kind {
	case KindPRComment:
		action = "PR comment"
	case KindPRReview:
		action = "PR review (" + i.ReviewEvent + ")"
	}
	prefix := ""
	if total > 1 {
		// Claude keys answers by question text, even for similar items.
		prefix = fmt.Sprintf("%d/%d · ", number, total)
	}
	body, note := i.Body, ""
	// Never send what the reader cannot see to the dialog.
	if strings.ContainsFunc(body, hidden) {
		note, body = " (escaped body)", strconv.Quote(body)
	}
	return fmt.Sprintf("%sPublish %s as @%s?%s\n%s\n\n%s", prefix, action, i.Snapshot.Actor.Login, note, i.Target.URL, body)
}

// Dialect is a harness's native question tool: the shape a draft's approval
// question takes and the events that correlate its answer.
type Dialect int

const (
	// DialectClaude is Claude Code's AskUserQuestion: at most four questions
	// per call, answers keyed by question text in PostToolUse.
	DialectClaude Dialect = iota
	// DialectOpenCode is OpenCode's question tool: one call for the whole
	// draft, answered through question or form events.
	DialectOpenCode
	// DialectAntigravity is Antigravity's ask_question tool: one call for the
	// whole draft, answered via transcript correlation in PostToolUse.
	DialectAntigravity
	// DialectGeneric is a generic harness's native question tool: one call for
	// the whole draft, answered via hook correlation.
	DialectGeneric
)

// AskUserQuestion, Claude Code's native question dialog, takes one to four
// questions per call. A draft of up to ten items is asked in batches of at
// most four, one call each; every batch is correlated with its own call.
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

// batch is one question call covering items [start, end). toolUseID is the
// correlated call; requestID is OpenCode's question or form request.
type batch struct {
	start, end int
	toolUseID  string
	requestID  string
	answered   bool
}

type antigravityQuestion struct {
	Question      string   `json:"question"`
	Options       []string `json:"options"`
	IsMultiSelect bool     `json:"is_multi_select,omitempty"`
}

type antigravityQuestions struct {
	Questions []antigravityQuestion `json:"questions"`
}

// batchesOf splits a draft's items into question batches: one per call of
// the dialect's question tool.
func (d Dialect) batchesOf(n int) []*batch {
	size := claudeMaxQuestions
	if d == DialectOpenCode || d == DialectAntigravity || d == DialectGeneric {
		size = n
	}
	var out []*batch
	for start := 0; start < n; start += size {
		out = append(out, &batch{start: start, end: min(start+size, n)})
	}
	return out
}

func antigravityQuestionsOf(d *draft) antigravityQuestions {
	out := antigravityQuestions{Questions: make([]antigravityQuestion, 0, len(d.question.Questions))}
	for _, q := range d.question.Questions {
		opts := make([]string, 0, len(q.Options))
		for _, o := range q.Options {
			opts = append(opts, o.Label)
		}
		out.Questions = append(out.Questions, antigravityQuestion{
			Question: q.Question,
			Options:  opts,
		})
	}
	return out
}

// questionsOf is the AskUserQuestion input the coordinator must submit
// unchanged for one batch.
func questionsOf(d *draft, b *batch) claudeQuestions {
	out := claudeQuestions{Questions: []claudeQuestion{}}
	for _, q := range d.question.Questions[b.start:b.end] {
		out.Questions = append(out.Questions, claudeQuestion{Question: q.Question, Header: q.Header, Options: q.Options})
	}
	return out
}

// questionBatches are every batch's AskUserQuestion input, in order.
func questionBatches(d *draft) []claudeQuestions {
	out := make([]claudeQuestions, len(d.batches))
	for n, b := range d.batches {
		out[n] = questionsOf(d, b)
	}
	return out
}

func (d *draft) batchFor(toolUseID string) *batch {
	for _, b := range d.batches {
		if b.toolUseID == toolUseID {
			return b
		}
	}
	return nil
}

// settle marks a batch answered; the draft is answered once every batch is.
func (d *draft) settle(b *batch) {
	b.answered = true
	d.answered = !slices.ContainsFunc(d.batches, func(o *batch) bool { return !o.answered })
}

// ErrPreAnswered refuses an AskUserQuestion call that carries its own
// answers: only the user may answer a publication question.
var ErrPreAnswered = errors.New("[question_preanswered] AskUserQuestion input must not carry answers or annotations; submit the draft's question arguments unchanged")

// QuestionAsked correlates the coordinator's PreToolUse(AskUserQuestion) with
// the not yet asked batch of the session's current draft whose questions it
// carries exactly. It returns ErrPreAnswered for a call that would answer
// itself, which the hook turns into a denial.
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
	if sess == nil || sess.deleted || d == nil || d.answered || s.requests[toolUseID] || len(s.requests) >= maxRequests {
		return nil
	}
	for _, b := range d.batches {
		if b.toolUseID != "" || b.answered || !allPending(d.items[b.start:b.end]) {
			continue
		}
		var wantQuestions any = questionsOf(d, b).Questions
		if s.dialect == DialectAntigravity || s.dialect == DialectGeneric {
			wantQuestions = antigravityQuestionsOf(d).Questions
		}
		if !exactJSON(in["questions"], wantQuestions) {
			continue
		}
		b.toolUseID = toolUseID
		s.requests[toolUseID] = true
		return nil
	}
	return nil
}

// QuestionAnswered applies the correlated PostToolUse(AskUserQuestion)
// result: answers keyed by question text. Anything but an exact option label
// declines the item.
func (s *Service) QuestionAnswered(sessionID, toolUseID string, response any) {
	s.expire()
	sess, d := s.currentDraft(sessionID)
	if s.disposed || sess == nil || sess.deleted || d == nil || d.answered || toolUseID == "" {
		return
	}
	b := d.batchFor(toolUseID)
	if b == nil || b.answered {
		return
	}
	d.settle(b)
	r, ok := record(response)
	answers, aok := record(r["answers"])
	valid := ok && aok && (s.dialect == DialectAntigravity || s.dialect == DialectGeneric || exactJSON(r["questions"], questionsOf(d, b).Questions))
	for n := b.start; n < b.end; n++ {
		i, q := d.items[n], d.question.Questions[n]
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

// QuestionFailed declines a batch whose correlated question was rejected or
// failed (PostToolUseFailure).
func (s *Service) QuestionFailed(sessionID, toolUseID string) {
	s.expire()
	sess, d := s.currentDraft(sessionID)
	if s.disposed || sess == nil || d == nil || d.answered || toolUseID == "" {
		return
	}
	b := d.batchFor(toolUseID)
	if b == nil || b.answered {
		return
	}
	d.settle(b)
	for _, i := range d.items[b.start:b.end] {
		i.Status = "declined"
	}
}
