package agentfm

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
)

// ClaudePolicyKey is the frontmatter key a rendered Claude Code agent carries
// its homonto policy under. Claude Code ignores keys it does not know; the
// PreToolUse hook homonto installs (`homonto runtime hook`) reads it for the
// running agent and enforces it (ADR 0095).
const ClaudePolicyKey = "homonto_policy"

// ClaudeExternalScopeDenial identifies a file tool call outside the agent's
// allowed roots, so the hook can suggest a workspace scratch directory.
const ClaudeExternalScopeDenial = "homonto policy: this agent may reach only the declared repositories, worktrees, its skills and workflow records outside the project"

// ClaudePolicy is the part of an agent's homonto: intent Claude Code cannot
// express in agent frontmatter: per-command shell rules, the directories it
// may not edit, and the spawn list. The hook evaluates it for every matching
// tool call.
type ClaudePolicy struct {
	Bash []PolicyRule `json:"bash,omitempty"`
	// EditDeny are directories the agent may not write: the coordinator's
	// workflow records for a writer.
	EditDeny []string `json:"editDeny,omitempty"`
	// Scoped limits the agent outside the project to External, as OpenCode's
	// per-agent external_directory rules do (ADR 0068).
	Scoped   bool     `json:"scoped,omitempty"`
	External []string `json:"external,omitempty"`
	// ExternalDeny are directories outside the project the agent may not
	// reach at all, even when External covers them.
	ExternalDeny []string `json:"externalDeny,omitempty"`
	// Spawn lists the agents it may dispatch; nil is unrestricted.
	Spawn *[]string `json:"spawn,omitempty"`
	// WebFetch exempts Claude Code's built-in web-fetch agent from Spawn: set
	// when the agent may fetch the web, because a session without the
	// WebFetch tool offers that agent in its place.
	WebFetch bool `json:"webFetch,omitempty"`
}

func (p ClaudePolicy) empty() bool {
	return len(p.Bash) == 0 && len(p.EditDeny) == 0 && !p.Scoped && len(p.ExternalDeny) == 0 && p.Spawn == nil
}

// EncodeClaudePolicy renders a policy as the frontmatter value: base64 JSON,
// so the value is one YAML-safe scalar whatever the patterns contain.
func EncodeClaudePolicy(p ClaudePolicy) string {
	b, _ := json.Marshal(p)
	return base64.StdEncoding.EncodeToString(b)
}

// DecodeClaudePolicy parses a frontmatter value.
func DecodeClaudePolicy(v string) (ClaudePolicy, error) {
	var p ClaudePolicy
	b, err := base64.StdEncoding.DecodeString(strings.Trim(strings.TrimSpace(v), `"`))
	if err != nil {
		return p, err
	}
	if err := json.Unmarshal(b, &p); err != nil {
		return p, err
	}
	return p, nil
}

// Claude Code tool names the intents map to.
var (
	claudeEditTools    = []string{"Edit", "Write", "MultiEdit", "NotebookEdit"}
	claudeNetworkTools = []string{"WebFetch", "WebSearch"}
)

// ClaudeWebFetchAgent is Claude Code's built-in agent whose only tool is
// WebFetch.
const ClaudeWebFetchAgent = "web-fetch"

// ClaudeRuntimeTools is the MCP tool prefix of homonto's runtime server.
const ClaudeRuntimeTools = "mcp__homonto"

// renderClaude returns the Claude Code frontmatter lines for an intent agent:
// its model, the tools it may never use, its turn budget, and the policy the
// hook enforces. A primary agent is the session's main agent (project setting
// `agent`), so it renders like any other agent.
func renderClaude(name string, h Homonto, spec ModelSpec, ctx *RenderContext, dirs directoryRules) ([]string, error) {
	if spec.Variant != "" {
		return nil, fmt.Errorf("agentfm: agent %q: a Claude Code agent takes an effort, not a variant", name)
	}
	if err := prepareBash(name, &h, &spec, ctx); err != nil {
		return nil, err
	}
	var lines []string
	if spec.Model != "" {
		lines = append(lines, fmt.Sprintf("model: %q", spec.Model))
	}
	if spec.Effort != "" {
		lines = append(lines, "effort: "+spec.Effort)
	}
	var denied []string
	if h.ReadOnly {
		denied = append(denied, claudeEditTools...)
	}
	if h.Bash != nil && !*h.Bash {
		// Monitor runs shell scripts too.
		denied = append(denied, "Bash", "Monitor")
	}
	if h.Network != nil && !*h.Network {
		denied = append(denied, claudeNetworkTools...)
	}
	if !h.Dialogs {
		denied = append(denied, "AskUserQuestion")
	}
	if h.Spawn != nil && len(*h.Spawn) == 0 {
		denied = append(denied, "Agent", "Task")
	}
	roles, err := BuiltinRoles()
	if err != nil {
		return nil, err
	}
	if role, builtin := roles[name]; !builtin || !role.Coordinator {
		// Only the coordinator reaches homonto's runtime tools (ADR 0047).
		denied = append(denied, ClaudeRuntimeTools)
	}
	if len(denied) > 0 {
		lines = append(lines, "disallowedTools: "+strings.Join(denied, ", "))
	}
	if h.Steps > 0 {
		lines = append(lines, fmt.Sprintf("maxTurns: %d", h.Steps))
	}
	p := ClaudePolicy{}
	if h.Bash == nil || *h.Bash {
		p.Bash = bashRules(h, spec.BashAllowAdd)
	}
	if !h.ReadOnly {
		p.EditDeny = cleanDirs(dirs.deny)
	}
	p.ExternalDeny = cleanDirs(dirs.deny)
	if dirs.scoped {
		p.Scoped = true
		p.External = slices.DeleteFunc(cleanDirs(dirs.allow), func(d string) bool { return slices.Contains(p.ExternalDeny, d) })
	}
	if h.Spawn != nil && len(*h.Spawn) > 0 {
		spawn := slices.Clone(*h.Spawn)
		p.Spawn = &spawn
		p.WebFetch = h.Network == nil || *h.Network
	}
	if !p.empty() {
		lines = append(lines, fmt.Sprintf("%s: %q", ClaudePolicyKey, EncodeClaudePolicy(p)))
	}
	return lines, nil
}

func cleanDirs(dirs []string) []string {
	var out []string
	for _, d := range dirs {
		out = append(out, filepath.Clean(d))
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// Decision is the outcome of a policy evaluation.
type Decision struct {
	Action string // "" (no opinion), allow, ask or deny
	Reason string
}

// claudeReadTools are the file tools whose path the directory scope covers
// besides the edit tools.
var claudeReadTools = []string{"Read", "Glob", "Grep", "LS"}

// Evaluate judges one tool call against the policy. cwd resolves relative
// paths; root is the project directory, inside which the external scope does
// not apply. It never widens a deny: "" leaves the harness's own rules in
// charge.
func (p ClaudePolicy) Evaluate(tool string, input map[string]any, cwd, root string) Decision {
	str := func(k string) string { v, _ := input[k].(string); return v }
	switch tool {
	case "Bash", "Monitor":
		command := str("command")
		// A WebSocket Monitor has no command: no shell rule may allow it.
		if len(p.Bash) == 0 || (tool == "Monitor" && command == "") {
			return Decision{}
		}
		action := ""
		for _, r := range p.Bash {
			if WildcardMatch(r.Pattern, command) {
				action = r.Action
			}
		}
		if action == "deny" {
			return Decision{"deny", "homonto policy denies this command for this agent"}
		}
		return Decision{Action: action}
	case "Agent", "Task":
		if p.Spawn == nil {
			return Decision{}
		}
		t := str("subagent_type")
		if p.WebFetch && t == ClaudeWebFetchAgent {
			return Decision{}
		}
		if !slices.Contains(*p.Spawn, t) {
			return Decision{"deny", fmt.Sprintf("homonto policy: this agent may dispatch only %s, not %q", strings.Join(*p.Spawn, ", "), t)}
		}
		return Decision{}
	}
	edit := slices.Contains(claudeEditTools, tool)
	if !edit && !slices.Contains(claudeReadTools, tool) {
		return Decision{}
	}
	path := str("file_path")
	if path == "" {
		path = str("notebook_path")
	}
	if path == "" {
		path = str("path")
	}
	if path == "" {
		path = cwd // Glob and Grep search the working directory by default.
	}
	if !filepath.IsAbs(path) {
		path = filepath.Join(cwd, path)
	}
	paths := []string{filepath.Clean(path), canonical(filepath.Clean(path))}
	in := func(dirs []string) bool {
		return slices.ContainsFunc(dirs, func(d string) bool {
			return slices.ContainsFunc(paths, func(p string) bool { return within(d, p) })
		})
	}
	if edit && in(p.EditDeny) {
		return Decision{"deny", "homonto policy: this agent may not edit coordinator-owned workflow records"}
	}
	if root != "" && in([]string{filepath.Clean(root), canonical(filepath.Clean(root))}) {
		return Decision{}
	}
	if in(p.ExternalDeny) {
		return Decision{"deny", "homonto policy: this agent may not reach coordinator-owned workflow records outside the project"}
	}
	if p.Scoped && !in(p.External) {
		return Decision{"deny", ClaudeExternalScopeDenial}
	}
	return Decision{}
}

// canonical resolves symlinks in the longest existing prefix of path.
func canonical(path string) string {
	if resolved, err := filepath.EvalSymlinks(path); err == nil {
		return resolved
	}
	parent := filepath.Dir(path)
	if parent == path {
		return path
	}
	return filepath.Join(canonical(parent), filepath.Base(path))
}

func within(dir, path string) bool {
	rel, err := filepath.Rel(dir, path)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel)
}

// WildcardMatch matches a shell rule pattern against a whole command: `*`
// matches any run of characters (including none and newlines), `?` any one
// character, everything else itself — the semantics OpenCode applies to the
// same rules.
func WildcardMatch(pattern, s string) bool {
	p, t := []rune(pattern), []rune(s)
	pi, ti, star, mark := 0, 0, -1, 0
	for ti < len(t) {
		switch {
		// Before the literal case: a `*` in the command is ordinary text and
		// must not use up the pattern's wildcard.
		case pi < len(p) && p[pi] == '*':
			star, mark = pi, ti
			pi++
		case pi < len(p) && (p[pi] == '?' || p[pi] == t[ti]):
			pi++
			ti++
		case star >= 0:
			pi = star + 1
			mark++
			ti = mark
		default:
			return false
		}
	}
	for pi < len(p) && p[pi] == '*' {
		pi++
	}
	return pi == len(p)
}

// ClaudePolicyOf reads the policy from a rendered Claude Code agent file; ok
// is false when the agent carries none.
func ClaudePolicyOf(content []byte) (ClaudePolicy, bool, error) {
	fm, _, found := split(content)
	if !found {
		return ClaudePolicy{}, false, nil
	}
	for _, line := range strings.Split(string(fm), "\n") {
		if v, ok := strings.CutPrefix(line, ClaudePolicyKey+":"); ok {
			p, err := DecodeClaudePolicy(v)
			if err != nil {
				return ClaudePolicy{}, false, errors.New("agentfm: malformed " + ClaudePolicyKey)
			}
			return p, true, nil
		}
	}
	return ClaudePolicy{}, false, nil
}
