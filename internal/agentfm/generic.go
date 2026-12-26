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

// GenericPolicyKey is the frontmatter key a rendered generic agent carries its
// homonto policy under. The PreToolUse hook (`homonto runtime hook --harness
// generic`) reads it for the running agent and enforces it.
const GenericPolicyKey = "homonto_policy"

// GenericPolicy is the compiled enforcement policy for a generic harness agent:
// shell rules, directory limits, capability flags, and spawn allowlist.
type GenericPolicy struct {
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
	Model        string       `json:"model,omitempty"`
	Effort       string       `json:"effort,omitempty"`
}

func (p GenericPolicy) empty() bool {
	return len(p.Bash) == 0 && len(p.EditDeny) == 0 && !p.Scoped && len(p.ExternalDeny) == 0 && p.Spawn == nil &&
		!p.ReadOnly && !p.NoBash && !p.NoNetwork && !p.NoDialogs && !p.NoSpawn && !p.Coordinator && p.Model == "" && p.Effort == ""
}

// EncodeGenericPolicy renders a policy as a base64 JSON scalar.
func EncodeGenericPolicy(p GenericPolicy) string {
	b, _ := json.Marshal(p)
	return base64.StdEncoding.EncodeToString(b)
}

// DecodeGenericPolicy parses a base64 JSON policy value.
func DecodeGenericPolicy(v string) (GenericPolicy, error) {
	var p GenericPolicy
	b, err := base64.StdEncoding.DecodeString(strings.Trim(strings.TrimSpace(v), `"`))
	if err != nil {
		return p, err
	}
	if err := json.Unmarshal(b, &p); err != nil {
		return p, err
	}
	return p, nil
}

func renderGeneric(name string, h Homonto, spec ModelSpec, ctx *RenderContext, dirs directoryRules) ([]string, error) {
	if spec.Variant != "" {
		return nil, fmt.Errorf("agentfm: agent %q: a generic agent does not take a variant", name)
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

	var lines []string
	if spec.Model != "" {
		lines = append(lines, fmt.Sprintf("model: %q", spec.Model))
	}

	p := GenericPolicy{
		Model:       spec.Model,
		Effort:      spec.Effort,
		ReadOnly:    h.ReadOnly,
		NoBash:      h.ReadOnly || (h.Bash != nil && !*h.Bash),
		NoNetwork:   h.Network != nil && !*h.Network,
		NoDialogs:   !h.Dialogs,
		NoSpawn:     !isCoord || h.Spawn == nil || len(*h.Spawn) == 0,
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
		lines = append(lines, fmt.Sprintf("%s: %q", GenericPolicyKey, EncodeGenericPolicy(p)))
	}
	return lines, nil
}

// GenericPolicyOf reads the policy from a rendered generic agent file; ok is
// false when the agent carries none.
func GenericPolicyOf(content []byte) (GenericPolicy, bool, error) {
	fm, _, found := split(content)
	if !found {
		return GenericPolicy{}, false, nil
	}
	for _, line := range strings.Split(string(fm), "\n") {
		if v, ok := strings.CutPrefix(line, GenericPolicyKey+":"); ok {
			p, err := DecodeGenericPolicy(v)
			if err != nil {
				return GenericPolicy{}, false, errors.New("agentfm: malformed " + GenericPolicyKey)
			}
			return p, true, nil
		}
	}
	return GenericPolicy{}, false, nil
}

// Evaluate judges one generic harness tool call against the policy.
func (p GenericPolicy) Evaluate(tool string, args map[string]any, cwd, root string) Decision {
	str := func(keys ...string) string {
		for _, k := range keys {
			if v, ok := args[k].(string); ok && v != "" {
				return v
			}
		}
		return ""
	}
	switch tool {
	case "bash", "Bash", "run_command", "shell":
		if p.NoBash {
			return Decision{"deny", "homonto policy denies shell execution for this agent"}
		}
		if len(p.Bash) == 0 {
			return Decision{}
		}
		cmd := str("command", "cmd", "CommandLine")
		if cmd == "" {
			return Decision{"ask", "command is missing"}
		}
		return evalGenericBash(p.Bash, cmd)
	case "write", "edit", "Write", "Edit", "write_file", "edit_file":
		if p.ReadOnly {
			return Decision{"deny", "homonto policy denies edits for this read-only agent"}
		}
		path := str("path", "file_path", "Path", "TargetFile")
		if d := evalDeny(p.EditDeny, path, cwd, root); d.Action != "" {
			return d
		}
		if p.Scoped {
			return evalScope(p.External, path, cwd, root)
		}
		return Decision{}
	case "read", "Read", "read_file", "grep", "Grep", "glob", "Glob", "ls", "find":
		path := str("path", "file_path", "Path")
		if path == "" {
			return Decision{}
		}
		if d := evalDeny(p.ExternalDeny, path, cwd, root); d.Action != "" {
			return d
		}
		if p.Scoped {
			return evalScope(p.External, path, cwd, root)
		}
		return Decision{}
	case "websearch", "WebSearch", "WebFetch", "search_web", "fetch":
		if p.NoNetwork {
			return Decision{"deny", "homonto policy denies network tools for this agent"}
		}
		return Decision{}
	case "question", "AskUserQuestion", "ask_question":
		if p.NoDialogs {
			return Decision{"deny", "homonto policy denies user dialogs for this agent"}
		}
		return Decision{}
	case "task", "Agent", "invoke_subagent", "subagent":
		if p.NoSpawn {
			return Decision{"deny", "homonto policy denies subagent dispatch for this agent"}
		}
		if p.Spawn == nil {
			return Decision{}
		}
		target := str("agent", "subagent_type", "TypeName", "name")
		if target == "" || !slices.Contains(*p.Spawn, target) {
			return Decision{"deny", fmt.Sprintf("homonto policy denies dispatching %q (allowed: %s)", target, strings.Join(*p.Spawn, ", "))}
		}
		return Decision{}
	}
	if strings.HasPrefix(tool, "homonto_") || strings.HasPrefix(tool, "mcp__homonto__") {
		if !p.Coordinator {
			return Decision{"deny", "only the homonto coordinator may call homonto runtime tools"}
		}
	}
	return Decision{}
}

func evalGenericBash(rules []PolicyRule, command string) Decision {
	action := ""
	for _, r := range rules {
		if WildcardMatch(r.Pattern, command) {
			action = r.Action
		}
	}
	switch action {
	case "deny":
		return Decision{"deny", "homonto policy denies this command for this agent"}
	case "ask":
		return Decision{"ask", "homonto policy requires confirmation for this command"}
	default:
		return Decision{}
	}
}

func evalDeny(deny []string, path, cwd, root string) Decision {
	if path == "" || len(deny) == 0 {
		return Decision{}
	}
	resolved := resolvePath(path, cwd, root)
	for _, dir := range deny {
		if pathWithin(resolved, dir) {
			return Decision{"deny", "homonto policy denies access to " + filepath.ToSlash(dir)}
		}
	}
	return Decision{}
}

func evalScope(allow []string, path, cwd, root string) Decision {
	if path == "" {
		return Decision{}
	}
	resolved := resolvePath(path, cwd, root)
	if root != "" && pathWithin(resolved, root) {
		return Decision{}
	}
	for _, dir := range allow {
		if pathWithin(resolved, dir) {
			return Decision{}
		}
	}
	return Decision{"deny", "homonto policy restricts access to declared project and external directories"}
}

func resolvePath(path, cwd, root string) string {
	if filepath.IsAbs(path) {
		return filepath.Clean(path)
	}
	base := cwd
	if base == "" {
		base = root
	}
	if base == "" {
		return filepath.Clean(path)
	}
	return filepath.Clean(filepath.Join(base, path))
}

func pathWithin(target, dir string) bool {
	rel, err := filepath.Rel(filepath.Clean(dir), filepath.Clean(target))
	if err != nil {
		return false
	}
	return rel == "." || (rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)))
}
