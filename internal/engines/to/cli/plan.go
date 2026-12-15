package tocli

import (
	"fmt"
	"regexp"
	"strings"
)

const finalVerifyLabel = "Final Verify:"

// checkboxLine and uncheckedTask recognize the task markers shared by doctor,
// handoff, and the to-do resume loop.
var (
	requiredTaskFields = []string{"Files", "Change", "Verify"}
	checkboxLine       = regexp.MustCompile(`^\s*[-*+]\s+\[[ xX]\](?:\s+|$)`)
	uncheckedTask      = regexp.MustCompile(`^\s*[-*+]\s+\[ \](?:\s+|$)`)
	taskContractField  = regexp.MustCompile(`^\s+[-*]\s+(` + strings.Join(requiredTaskFields, "|") + `):\s*\S`)
	finalVerifyLine    = regexp.MustCompile(`^\s*` + regexp.QuoteMeta(finalVerifyLabel) + `\s*\S`)
)

type planTaskBlock struct {
	start int
	end   int
}

func planTaskBlocks(lines []string) []planTaskBlock {
	blocks := []planTaskBlock{}
	for i := 0; i < len(lines); i++ {
		if !checkboxLine.MatchString(lines[i]) {
			continue
		}
		indent := leadingIndent(lines[i])
		end := i + 1
		for end < len(lines) {
			if strings.TrimSpace(lines[end]) != "" && leadingIndent(lines[end]) <= indent {
				break
			}
			end++
		}
		blocks = append(blocks, planTaskBlock{start: i, end: end})
		i = end - 1
	}
	return blocks
}

func leadingIndent(line string) int {
	return len(line) - len(strings.TrimLeft(line, " \t"))
}

// Keep line numbers stable for diagnostics. Examples and pasted test output
// in fenced blocks are neither tasks nor completion evidence.
func planLines(plan string) []string {
	lines := strings.Split(plan, "\n")
	var fence string
	for i, line := range lines {
		text := strings.TrimSpace(line)
		if fence != "" {
			lines[i] = ""
			if strings.HasPrefix(text, fence) && strings.Trim(text, fence[:1]) == "" {
				fence = ""
			}
		} else if strings.HasPrefix(text, "```") || strings.HasPrefix(text, "~~~") {
			fence = text[:len(text)-len(strings.TrimLeft(text, text[:1]))]
			lines[i] = ""
		} else if text == "## Verification" {
			return lines[:i]
		}
	}
	return lines
}

func hasUncheckedTask(plan string) bool {
	for _, line := range planLines(plan) {
		if uncheckedTask.MatchString(line) {
			return true
		}
	}
	return false
}

// planContractFindings checks the plan shape for doctor, handoff and done.
// Only done requires the tasks to have been checked off.
func planContractFindings(plan string) []string {
	lines := planLines(plan)
	blocks := planTaskBlocks(lines)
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
		if strings.TrimSpace(checkboxLine.ReplaceAllString(lines[block.start], "")) == "" {
			findings = append(findings, fmt.Sprintf("plan task on line %d needs an outcome", block.start+1))
		}
		present := map[string]bool{}
		for _, line := range lines[block.start+1 : block.end] {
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
			findings = append(findings, fmt.Sprintf("plan task on line %d is missing %s", block.start+1, strings.Join(missing, ", ")))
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
