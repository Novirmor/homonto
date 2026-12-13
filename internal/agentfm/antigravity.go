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

// AntigravityPolicyKey is the frontmatter key a rendered Antigravity agent
// carries its homonto policy under. The PreToolUse hook (`homonto runtime hook
// --harness antigravity`) reads it for the running agent and enforces it.
const AntigravityPolicyKey = "homonto_policy"

// AntigravityPolicy is the compiled enforcement policy for an Antigravity agent:
// shell rules, directory limits, capability flags, and spawn allowlist.
type AntigravityPolicy struct {
	Bash         []PolicyRule `json:"bash,omitempty"`
	EditDeny     []string     `json:"editDeny,omitempty"`
	Scoped       bool         `json:"scoped,omitempty"`
	External     []string     `json:"external,omitempty"`
	ExternalDeny []string     `json:"externalDeny,omitempty"`
	Spawn        *[]string    `json:"spawn,omitempty"`
	ReadOnly     bool         `json:"readOnly,omitempty"`
	NoBash       bool         `json:"noBash,omitempty"`
	NoNetwork    bool         `json:"noNetwork,omitempty"`
	NoDialogs    bool         `json:"noDialogs,omitempty"`
	NoSpawn      bool         `json:"noSpawn,omitempty"`
	Coordinator  bool         `json:"coordinator,omitempty"`
}

func (p AntigravityPolicy) empty() bool {
	return len(p.Bash) == 0 && len(p.EditDeny) == 0 && !p.Scoped && len(p.ExternalDeny) == 0 && p.Spawn == nil &&
		!p.ReadOnly && !p.NoBash && !p.NoNetwork && !p.NoDialogs && !p.NoSpawn && !p.Coordinator
}

// EncodeAntigravityPolicy renders a policy as a base64 JSON scalar.
func EncodeAntigravityPolicy(p AntigravityPolicy) string {
	b, _ := json.Marshal(p)
	return base64.StdEncoding.EncodeToString(b)
}

// DecodeAntigravityPolicy parses a base64 JSON policy value.
func DecodeAntigravityPolicy(v string) (AntigravityPolicy, error) {
	var p AntigravityPolicy
	b, err := base64.StdEncoding.DecodeString(strings.Trim(strings.TrimSpace(v), `"`))
	if err != nil {
		return p, err
	}
	if err := json.Unmarshal(b, &p); err != nil {
		return p, err
	}
	return p, nil
}

// Antigravity tool names mapped to capability classes.
var (
	antigravityEditTools    = []string{"write_file", "edit_file"}
	antigravityReadTools    = []string{"read_file"}
	antigravityNetworkTools = []string{"search_web"}
)

func renderAntigravity(name string, h Homonto, spec ModelSpec, ctx *RenderContext, dirs claudeDirs) ([]string, error) {
	if spec.Variant != "" {
		return nil, fmt.Errorf("agentfm: agent %q: an Antigravity agent does not take a variant", name)
	}
	if spec.Effort != "" {
		return nil, fmt.Errorf("agentfm: agent %q: an Antigravity agent does not take an effort", name)
	}
	switch spec.Model {
	case "", "inherit", "flash_lite", "flash", "pro":
	default:
		return nil, fmt.Errorf("agentfm: agent %q: model %q must be an Antigravity model (inherit, flash_lite, flash, pro)", name, spec.Model)
	}
	if err := prepareBash(name, &h, &spec, ctx); err != nil {
		return nil, err
	}
	roles, err := BuiltinRoles()
	if err != nil {
		return nil, err
	}
	role, builtin := roles[name]
	isCoord := builtin && role.Coordinator

	enableWrite := !h.ReadOnly && (h.Bash == nil || *h.Bash)
	enableMCP := isCoord
	enableSubagent := h.Spawn == nil || len(*h.Spawn) > 0

	var lines []string
	if spec.Model != "" {
		lines = append(lines, fmt.Sprintf("model: %q", spec.Model))
	}
	lines = append(lines,
		fmt.Sprintf("enable_write_tools: %t", enableWrite),
		fmt.Sprintf("enable_mcp_tools: %t", enableMCP),
		fmt.Sprintf("enable_subagent_tools: %t", enableSubagent),
	)

	p := AntigravityPolicy{
		ReadOnly:    h.ReadOnly,
		NoBash:      h.Bash != nil && !*h.Bash,
		NoNetwork:   h.Network != nil && !*h.Network,
		NoDialogs:   !h.Dialogs,
		NoSpawn:     h.Spawn != nil && len(*h.Spawn) == 0,
		Coordinator: isCoord,
	}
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
	}
	if !p.empty() {
		lines = append(lines, fmt.Sprintf("%s: %q", AntigravityPolicyKey, EncodeAntigravityPolicy(p)))
	}
	return lines, nil
}

// AntigravityPolicyOf reads the policy from a rendered Antigravity agent file;
// ok is false when the agent carries none.
func AntigravityPolicyOf(content []byte) (AntigravityPolicy, bool, error) {
	fm, _, found := split(content)
	if !found {
		return AntigravityPolicy{}, false, nil
	}
	for _, line := range strings.Split(string(fm), "\n") {
		if v, ok := strings.CutPrefix(line, AntigravityPolicyKey+":"); ok {
			p, err := DecodeAntigravityPolicy(v)
			if err != nil {
				return AntigravityPolicy{}, false, errors.New("agentfm: malformed " + AntigravityPolicyKey)
			}
			return p, true, nil
		}
	}
	return AntigravityPolicy{}, false, nil
}

// Evaluate judges one Antigravity tool call against the policy.
func (p AntigravityPolicy) Evaluate(tool string, args map[string]any, cwd, root string) Decision {
	str := func(k string) string { v, _ := args[k].(string); return v }
	switch tool {
	case "run_command":
		if p.NoBash {
			return Decision{"deny", "homonto policy denies shell execution for this agent"}
		}
		if len(p.Bash) == 0 {
			return Decision{}
		}
		command := str("CommandLine")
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
	case "invoke_subagent", "define_subagent":
		if p.NoSpawn {
			return Decision{"deny", "homonto policy: this agent may not dispatch subagents"}
		}
		if p.Spawn == nil {
			return Decision{}
		}
		if len(*p.Spawn) == 0 {
			return Decision{"deny", "homonto policy: this agent may not dispatch subagents"}
		}
		target := str("TypeName")
		if target == "" {
			target = str("Name")
		}
		if target == "" {
			target = str("Role")
		}
		if target != "" && !slices.Contains(*p.Spawn, target) {
			return Decision{"deny", fmt.Sprintf("homonto policy: this agent may dispatch only %s, not %q", strings.Join(*p.Spawn, ", "), target)}
		}
		return Decision{}
	case "ask_question":
		if p.NoDialogs {
			return Decision{"deny", "homonto policy denies user dialogs for this agent"}
		}
		return Decision{}
	}
	if slices.Contains(antigravityNetworkTools, tool) {
		if p.NoNetwork {
			return Decision{"deny", "homonto policy denies network tools for this agent"}
		}
		return Decision{}
	}

	edit := slices.Contains(antigravityEditTools, tool)
	if !edit && !slices.Contains(antigravityReadTools, tool) {
		return Decision{}
	}
	if edit && p.ReadOnly {
		return Decision{"deny", "homonto policy: this agent is read-only"}
	}
	path := str("Path")
	if path == "" {
		path = str("path")
	}
	if path == "" {
		path = cwd
	}
	if !filepath.IsAbs(path) {
		path = filepath.Join(cwd, path)
	}
	paths := []string{filepath.Clean(path), canonical(filepath.Clean(path))}
	in := func(dirs []string) bool {
		return slices.ContainsFunc(dirs, func(d string) bool {
			return slices.ContainsFunc(paths, func(candidate string) bool { return within(d, candidate) })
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
		return Decision{"deny", "homonto policy: this agent may reach only the declared repositories, worktrees, its skills and workflow records outside the project"}
	}
	return Decision{}
}
