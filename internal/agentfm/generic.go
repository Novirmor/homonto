package agentfm

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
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

// Generic harness tool names, lower-cased, mapped to capability classes.
var (
	genericShellTools    = []string{"bash", "run_command", "shell", "exec", "exec_command", "execute_command", "powershell"}
	genericEditTools     = []string{"write", "edit", "write_file", "edit_file", "multiedit", "multi_edit", "notebookedit", "notebook_edit", "apply_patch", "patch"}
	genericReadTools     = []string{"read", "read_file"}
	genericSearchTools   = []string{"grep", "glob", "ls", "list", "find"}
	genericNetworkTools  = []string{"websearch", "web_search", "webfetch", "web_fetch", "search_web", "fetch"}
	genericQuestionTools = []string{"question", "askuserquestion", "ask_question"}
	genericSpawnTools    = []string{"task", "agent", "invoke_subagent", "subagent", "spawn_agent"}
	// genericNeutralTools touch no file, process or network.
	genericNeutralTools = []string{"todo", "todowrite", "todo_write", "todoread", "todo_read", "update_plan", "skill", "send_message"}

	genericPathKeys  = []string{"path", "file_path", "filePath", "Path", "TargetFile", "notebook_path", "notebookPath"}
	genericPatchFile = regexp.MustCompile(`(?m)^\*\*\* (?:(?:Add|Update|Delete) File|Move to): (.+?)\s*$`)
)

// Evaluate judges one generic harness tool call against the policy. Tool names
// match case-insensitively. A worker may use only tools homonto can classify:
// an unknown one could edit, execute or dispatch without being checked.
func (p GenericPolicy) Evaluate(tool string, args map[string]any, cwd, root string) Decision {
	name := strings.ToLower(tool)
	is := func(class []string) bool { return slices.Contains(class, name) }
	switch {
	case strings.HasPrefix(name, "homonto_"), strings.HasPrefix(name, "mcp__homonto__"), strings.HasPrefix(name, "mcp_homonto_"):
		if !p.Coordinator {
			return Decision{"deny", "only the homonto coordinator may call homonto runtime tools"}
		}
		return Decision{}
	case is(genericShellTools):
		if p.NoBash {
			return Decision{"deny", "homonto policy denies shell execution for this agent"}
		}
		if len(p.Bash) == 0 {
			return Decision{}
		}
		cmd := firstString(args, "command", "cmd", "CommandLine")
		if cmd == "" {
			return Decision{"ask", "command is missing"}
		}
		return evalGenericBash(p.Bash, cmd)
	case is(genericEditTools):
		if p.ReadOnly {
			return Decision{"deny", "homonto policy denies edits for this read-only agent"}
		}
		return p.evalPaths(genericEditPaths(args), true, cwd, root)
	case is(genericReadTools):
		return p.evalPaths(genericPaths(args), false, cwd, root)
	case is(genericSearchTools):
		paths := genericPaths(args)
		base := "."
		if len(paths) > 0 {
			base = paths[0]
		} else {
			paths = []string{base}
		}
		// A file pattern can itself leave the search directory. Grep's
		// pattern is a regular expression, not a path.
		if name != "grep" {
			if pattern := firstString(args, "pattern", "glob"); pattern != "" {
				if i := strings.IndexAny(pattern, "*?[{"); i >= 0 {
					pattern = pattern[:i]
				}
				if !filepath.IsAbs(pattern) && !strings.HasPrefix(pattern, "~") {
					pattern = filepath.Join(base, pattern)
				}
				paths = append(paths, pattern)
			}
		}
		return p.evalPaths(paths, false, cwd, root)
	case is(genericNetworkTools):
		if p.NoNetwork {
			return Decision{"deny", "homonto policy denies network tools for this agent"}
		}
		return Decision{}
	case is(genericQuestionTools):
		if p.NoDialogs {
			return Decision{"deny", "homonto policy denies user dialogs for this agent"}
		}
		return Decision{}
	case is(genericSpawnTools):
		return p.evalSpawn(args)
	case is(genericNeutralTools), p.Coordinator:
		return Decision{}
	}
	return Decision{"deny", fmt.Sprintf("homonto policy: tool %q is not available to workers", tool)}
}

func firstString(args map[string]any, keys ...string) string {
	for _, k := range keys {
		if v, ok := args[k].(string); ok && v != "" {
			return v
		}
	}
	return ""
}

// genericPaths returns every path argument, not just the first: a call naming
// two different paths must not pass on the harmless one.
func genericPaths(args map[string]any) []string {
	var out []string
	for _, k := range genericPathKeys {
		if v, ok := args[k].(string); ok && v != "" {
			out = append(out, v)
		}
	}
	return out
}

func genericEditPaths(args map[string]any) []string {
	out := genericPaths(args)
	if edits, ok := args["edits"].([]any); ok {
		for _, raw := range edits {
			edit, _ := raw.(map[string]any)
			out = append(out, genericPaths(edit)...)
		}
	}
	for _, k := range []string{"patch", "patchText", "input"} {
		text, _ := args[k].(string)
		for _, m := range genericPatchFile.FindAllStringSubmatch(text, -1) {
			out = append(out, m[1])
		}
	}
	return out
}

func (p GenericPolicy) evalSpawn(args map[string]any) Decision {
	if p.NoSpawn || p.Spawn == nil {
		return Decision{"deny", "homonto policy denies subagent dispatch for this agent"}
	}
	var specs []any
	for _, k := range []string{"tasks", "chain", "Subagents"} {
		batch, _ := args[k].([]any)
		specs = append(specs, batch...)
	}
	targetKeys := []string{"agent", "subagent_type", "TypeName", "name"}
	if len(specs) == 0 || firstString(args, targetKeys...) != "" {
		specs = append(specs, args)
	}
	for _, raw := range specs {
		spec, _ := raw.(map[string]any)
		target := firstString(spec, targetKeys...)
		if target == "" || !slices.Contains(*p.Spawn, target) {
			return Decision{"deny", fmt.Sprintf("homonto policy denies dispatching %q (allowed: %s)", target, strings.Join(*p.Spawn, ", "))}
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

// evalPaths applies the directory limits to each path, following symlinks so a
// link inside the project cannot reach outside it.
func (p GenericPolicy) evalPaths(paths []string, edit bool, cwd, root string) Decision {
	if len(paths) == 0 {
		return Decision{"deny", "homonto policy: missing file path"}
	}
	for _, path := range paths {
		if d := p.evalPath(path, edit, cwd, root); d.Action != "" {
			return d
		}
	}
	return Decision{}
}

func (p GenericPolicy) evalPath(path string, edit bool, cwd, root string) Decision {
	if path == "~" || strings.HasPrefix(path, "~/") {
		home, err := os.UserHomeDir()
		if err != nil {
			return Decision{"deny", "homonto policy: cannot resolve the home directory"}
		}
		path = filepath.Join(home, path[1:])
	}
	if !filepath.IsAbs(path) {
		if cwd == "" {
			cwd = root
		}
		path = filepath.Join(cwd, path)
	}
	path = filepath.Clean(path)
	real := canonical(path)
	in := func(dirs []string) bool {
		return slices.ContainsFunc(dirs, func(d string) bool {
			return within(d, path) || within(d, real) || within(canonical(d), real)
		})
	}
	if edit && in(p.EditDeny) {
		return Decision{"deny", "homonto policy: this agent may not edit coordinator-owned workflow records"}
	}
	if root != "" && within(canonical(filepath.Clean(root)), real) {
		return Decision{}
	}
	if in(p.ExternalDeny) {
		return Decision{"deny", "homonto policy: this agent may not reach coordinator-owned workflow records outside the project"}
	}
	if p.Scoped && !slices.ContainsFunc(p.External, func(d string) bool { return within(canonical(d), real) }) {
		return Decision{"deny", "homonto policy restricts access to declared project and external directories"}
	}
	return Decision{}
}
