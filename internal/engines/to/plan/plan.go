// Package plan reads the to task contract for both the engine and observers.
package plan

import (
	"bufio"
	"fmt"
	"io"
	"regexp"
	"strings"
)

const FinalVerifyLabel = "Final Verify:"

// checkboxLine and uncheckedTask recognize the task markers shared by doctor,
// handoff, and the to-do resume loop.
var (
	requiredTaskFields = []string{"Files", "Change", "Verify"}
	checkboxLine       = regexp.MustCompile(`^\s*[-*+]\s+\[[ xX]\](?:\s+|$)`)
	uncheckedTask      = regexp.MustCompile(`^\s*[-*+]\s+\[ \](?:\s+|$)`)
	taskContractField  = regexp.MustCompile(`^\s+[-*+]\s+(` + strings.Join(requiredTaskFields, "|") + `):\s*\S`)
	finalVerifyLine    = regexp.MustCompile(`^\s*` + regexp.QuoteMeta(FinalVerifyLabel) + `\s*\S`)
)

type TaskBlock struct {
	Start, End int
	Unchecked  bool
}

func TaskBlocks(lines []string) []TaskBlock {
	blocks := []TaskBlock{}
	for i := 0; i < len(lines); i++ {
		if !checkboxLine.MatchString(lines[i]) {
			continue
		}
		indent := leadingIndent(lines[i])
		end := i + 1
		for end < len(lines) {
			// Progress counts every checkbox, including an indented one. Its
			// fields belong to that task and cannot complete its parent.
			if checkboxLine.MatchString(lines[end]) || (strings.TrimSpace(lines[end]) != "" && leadingIndent(lines[end]) <= indent) {
				break
			}
			end++
		}
		blocks = append(blocks, TaskBlock{Start: i, End: end, Unchecked: uncheckedTask.MatchString(lines[i])})
		i = end - 1
	}
	return blocks
}

func leadingIndent(line string) int {
	return len(line) - len(strings.TrimLeft(line, " \t"))
}

// Examples and pasted output are neither tasks nor completion evidence.
type section struct {
	fence        string
	verification bool
}

func (s *section) next(line string) (string, bool) {
	text := strings.TrimSpace(line)
	switch {
	case s.fence != "":
		if strings.HasPrefix(text, s.fence) && strings.Trim(text, s.fence[:1]) == "" {
			s.fence = ""
		}
	case strings.HasPrefix(text, "```") || strings.HasPrefix(text, "~~~"):
		s.fence = text[:len(text)-len(strings.TrimLeft(text, text[:1]))]
	case text == "## Verification":
		s.verification = true
	case s.verification:
		if strings.HasPrefix(text, "# ") || strings.HasPrefix(text, "## ") {
			s.verification = false
			return line, true
		}
	default:
		return line, true
	}
	return "", true
}

// Lines preserves line numbers for diagnostics and excerpts.
func Lines(plan string) []string {
	lines := strings.Split(plan, "\n")
	var s section
	for i, line := range lines {
		content, ok := s.next(line)
		if !ok {
			return lines[:i]
		}
		lines[i] = content
	}
	return lines
}

// Progress is a position in the plan, not a claim about task dependencies.
type Progress struct {
	Completed          int `json:"completed"`
	Total              int `json:"total"`
	FirstUncheckedLine int `json:"firstUncheckedLine,omitempty"`
}

func (p *Progress) observe(line string, n int) {
	if !checkboxLine.MatchString(line) {
		return
	}
	p.Total++
	if !uncheckedTask.MatchString(line) {
		p.Completed++
	} else if p.FirstUncheckedLine == 0 {
		p.FirstUncheckedLine = n
	}
}

// Summarize uses the complete in-memory plan, even when a pasted line
// exceeds the scanner limit used for streaming inventory reads.
func Summarize(plan string) Progress {
	var p Progress
	for i, line := range Lines(plan) {
		p.observe(line, i+1)
	}
	return p
}

// Scan streams task counts without retaining the plan in an inventory.
func Scan(r io.Reader) (Progress, error) {
	var p Progress
	var s section
	sc := bufio.NewScanner(r)
	for n := 1; sc.Scan(); n++ {
		line, ok := s.next(sc.Text())
		if !ok {
			break
		}
		p.observe(line, n)
	}
	if sc.Err() != nil {
		return Progress{}, sc.Err()
	}
	return p, nil
}

func HasUncheckedTask(plan string) bool {
	for _, line := range Lines(plan) {
		if uncheckedTask.MatchString(line) {
			return true
		}
	}
	return false
}

// Findings checks the plan shape for doctor, handoff and done.
// Only done requires the tasks to have been checked off.
func Findings(plan string) []string {
	lines := Lines(plan)
	blocks := TaskBlocks(lines)
	noChanges := false
	for _, line := range lines {
		if reason, ok := strings.CutPrefix(line, "No changes:"); ok {
			reason = strings.TrimSpace(reason)
			if noChanges || len(blocks) > 0 || reason == "" || reason == "<reason>" {
				return []string{"plan.md needs either tasks or a single `No changes:` line with a reason"}
			}
			noChanges = true
		}
	}
	if len(blocks) == 0 && !noChanges {
		return []string{"plan.md has no `- [ ]` task checkboxes; record a task or explain `No changes: <reason>`"}
	}

	findings := []string{}
	for _, block := range blocks {
		if strings.TrimSpace(checkboxLine.ReplaceAllString(lines[block.Start], "")) == "" {
			findings = append(findings, fmt.Sprintf("plan task on line %d needs an outcome", block.Start+1))
		}
		present := map[string]bool{}
		for _, line := range lines[block.Start+1 : block.End] {
			match := taskContractField.FindStringSubmatch(line)
			if len(match) > 1 {
				present[match[1]] = true
			}
		}
		missing := []string{}
		for _, field := range requiredTaskFields {
			if !present[field] {
				missing = append(missing, fmt.Sprintf("`%s:`", field))
			}
		}
		if len(missing) > 0 {
			findings = append(findings, fmt.Sprintf("plan task on line %d is missing %s", block.Start+1, strings.Join(missing, ", ")))
		}
	}

	hasFinalVerify := false
	for _, line := range lines {
		if finalVerifyLine.MatchString(line) {
			hasFinalVerify = true
			break
		}
	}
	if !hasFinalVerify {
		findings = append(findings, "plan.md has no non-empty `Final Verify:` line")
	}
	return findings
}
