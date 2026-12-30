// Package agentfm renders harness subagent frontmatter from one neutral source.
//
// An agent declares its intent once, tool-neutrally, in a `homonto:` frontmatter
// block, and Render() emits the tool's native dialect: OpenCode, or the
// Claude Code renderer (claude.go):
//
//	---
//	name: onto-reviewer
//	description: ...
//	mode: subagent
//	homonto:
//	  read_only: true       # deny edits/writes
//	  bash: false           # optional; false denies bash (default: allowed)
//	  network: true         # optional; explicitly allow/deny web fetch/search
//	  dialogs: true         # allow the interactive question/dialog tool
//	  spawn: []             # delegation topology: agents this one may dispatch
//	  primary: true         # OpenCode primary agent
//	  steps: 60             # iteration budget (OpenCode steps)
//	---
//	<prompt body>
//
// OpenCode requires an explicit model and uses ordered permissions. Claude
// Code can inherit the session model and uses tool lists and a policy hook.
package agentfm

import (
	"bytes"
	"fmt"
	"path/filepath"
	"sort"
	"strings"
	"unicode"

	"gopkg.in/yaml.v3"
)

// Homonto is the neutral capability intent declared under the `homonto:` key.
// Model selection is config-driven ([subagents.<name>.<tool>]); unknown neutral
// capability fields are rejected rather than silently ignored.
type Homonto struct {
	ReadOnly    bool      `yaml:"read_only"`              // deny edits/writes
	Bash        *bool     `yaml:"bash"`                   // nil = default (allowed); false = deny
	Network     *bool     `yaml:"network"`                // nil = tool default; true/false = allow/deny web fetch/search
	BashDefault string    `yaml:"bash_default,omitempty"` // empty/ask = guarded; allow = trusted shell execution
	BashAllow   []string  `yaml:"bash_allow"`             // allowed shell commands above the baseline
	BashAsk     []string  `yaml:"bash_ask,omitempty"`     // protected prompts, including after config additions
	BashDeny    []string  `yaml:"bash_deny"`              // denied even inside bash_allow's reach; rendered last so it wins
	Dialogs     bool      `yaml:"dialogs"`                // allow the question/dialog tool
	Spawn       *[]string `yaml:"spawn"`                  // nil = unrestricted; [] = none; [a,b] = only these
	Primary     bool      `yaml:"primary"`                // OpenCode primary agent
	Steps       int       `yaml:"steps,omitempty"`        // OpenCode iteration budget
}

// ModelSpec is a fully-resolved model choice for one tool: which model, which
// variant of it, and how hard to think. Each tool spells these differently —
// see Render — so they are carried neutrally and rendered per tool.
type ModelSpec struct {
	Model   string
	Variant string
	Effort  string
	Steps   *int
	// BashAllowAdd appends exact commands to the agent's base bash_allow
	// before protected asks, composition guards, and final denies.
	BashAllowAdd []string
}

// RenderContext carries one harness's overrides keyed by subagent name.
// Production OpenCode renders require a model. Catalog tests may pass nil.
type RenderContext struct {
	FallbackTool, GitHubTools bool
	Overrides                 map[string]ModelSpec
	// Names maps catalog identities to their single installed host name.
	Names map[string]string
	// ShellProxy is the resolved tooling provider; only "rtk" derives wrapped
	// allows. Protected asks and trusted-shell denies also cover RTK without it.
	ShellProxy string
	// ExternalDirectoriesByAgent names the resolved workspace directories that each
	// bundled role may access; read-only roles retain shell/edit denials. The engine owns this map so a
	// custom agent cannot self-grant access by declaring frontmatter.
	ExternalDirectoriesByAgent map[string][]string
	// ExternalDirectoryDeniesByAgent excludes coordinator-owned records even
	// when they lie beneath an otherwise trusted source root. Denies render last.
	ExternalDirectoryDeniesByAgent map[string][]string
	// EditDirectoryDeniesByAgent additionally carries V2 location-relative paths
	// used for internal edits instead of the absolute external-path form.
	EditDirectoryDeniesByAgent map[string][]string
	// Targets names actually projected to this tool. It lets materialization skip
	// an unselected tool variant without weakening validation for selected agents.
	Targets map[string]bool
	// CoordinatorAgents replaces the static dispatch list with installed workers.
	// A pointer distinguishes an intentionally empty list from catalog-only renders.
	CoordinatorAgents  *[]string
	ExpertWorkers      map[string]bool
	CoordinatorContext string
}

// NeedsTransform reports whether content carries a `homonto:` frontmatter block
// (and therefore must be rendered per tool rather than projected verbatim).
// Malformed capability intent is an error: treating it as verbatim would drop
// its declared permissions during projection.
func NeedsTransform(content []byte) (bool, error) {
	fm, _, ok := split(content)
	if !ok {
		if bytes.HasPrefix(bytes.TrimPrefix(content, []byte("\xef\xbb\xbf")), []byte("---")) {
			return false, fmt.Errorf("agentfm: malformed frontmatter fence; use --- on separate LF or CRLF lines")
		}
		return false, nil
	}
	_, has, err := parseHomonto(fm)
	return has, err
}

// ValidateInstalledName keeps native/verbatim agent metadata from overriding
// the filename alias. It never rewrites content owned by the user.
func ValidateInstalledName(name string, content []byte) error {
	fm, _, ok := split(content)
	if !ok {
		_, err := NeedsTransform(content)
		return err
	}
	var header struct {
		Name string `yaml:"name"`
	}
	if err := yaml.Unmarshal(fm, &header); err != nil {
		return fmt.Errorf("agentfm: malformed frontmatter: %w", err)
	}
	if header.Name != "" && header.Name != name {
		return fmt.Errorf("frontmatter name %q conflicts with installed alias %q; use the matching config key or update the source name (linked content is not rewritten)", header.Name, name)
	}
	return nil
}

// ModelFields extracts just the routing settings for a human-readable preview.
// Agent prompts and other frontmatter never enter the preview.
func ModelFields(content []byte) (model, effort, variant string) {
	fm, _, ok := split(content)
	if !ok {
		return "", "", ""
	}
	var fields struct {
		Model   string `yaml:"model"`
		Effort  string `yaml:"effort"`
		Variant string `yaml:"variant"`
	}
	if err := yaml.Unmarshal(fm, &fields); err != nil {
		return "", "", ""
	}
	return fields.Model, fields.Effort, fields.Variant
}

// ProjectsFor reports whether the harness renders this agent.
func ProjectsFor(content []byte, tool string) (bool, error) {
	// Projection is decided by the neutral block alone (primary vs not), never by
	// the model spec, so an empty context is the right question to ask here.
	rendered, err := Render("", content, tool, nil)
	if err != nil {
		return false, err
	}
	return rendered != nil, nil
}

// Render returns content rewritten for the harness, or nil bytes when
// the agent must NOT be projected for that tool. Content with no frontmatter
// or no `homonto:` block is returned unchanged.
func Render(name string, content []byte, tool string, ctx *RenderContext) ([]byte, error) {
	fm, body, ok := split(content)
	if !ok {
		if _, err := NeedsTransform(content); err != nil {
			return nil, err
		}
		return content, nil
	}
	h, has, err := parseHomonto(fm)
	if err != nil {
		// A malformed `homonto:` block must NOT be silently projected as if
		// the agent had no neutral capability intent — that would emit a
		// weakened agent (no model line, default permissions) with no signal.
		// Name the parse failure so a typo in the block is loud, not silent.
		return nil, fmt.Errorf("agentfm: malformed homonto block: %w", err)
	}
	if !has {
		installedName := name
		if ctx != nil && ctx.Names[name] != "" {
			installedName = ctx.Names[name]
		}
		if installedName != "" {
			if err := ValidateInstalledName(installedName, content); err != nil {
				return nil, fmt.Errorf("agentfm: builtin %q native projection: %w", name, err)
			}
		}
		return content, nil
	}

	spec, dirs, err := resolveOverrides(name, content, tool, ctx, &h)
	if err != nil {
		return nil, err
	}
	kept := sharedFrontmatter(fm, name, tool, ctx)
	var extra []string
	switch tool {
	case "opencode":
		extra, err = renderOpenCode(name, h, spec, ctx, dirs)
	case "claude":
		extra, err = renderClaude(name, h, spec, ctx, dirs)
	case "antigravity":
		extra, err = renderAntigravity(name, h, spec, ctx, dirs)
	case "generic":
		extra, err = renderGeneric(name, h, spec, ctx, dirs)
	default:
		return nil, fmt.Errorf("agentfm: unknown tool %q", tool)
	}
	if err != nil {
		return nil, err
	}
	return assembleAgent(name, ctx, kept, extra, body)
}

// A missing scope inherits the host defaults. An explicitly empty scope
// denies every external directory.
type directoryRules struct {
	allow, deny []string
	editDeny    []string
	scoped      bool
}

func (ctx *RenderContext) directoryRules(name string) (directoryRules, error) {
	var dirs directoryRules
	dirs.allow, dirs.scoped = ctx.ExternalDirectoriesByAgent[name]
	dirs.deny = ctx.ExternalDirectoryDeniesByAgent[name]
	dirs.editDeny = append(append([]string(nil), dirs.deny...), ctx.EditDirectoryDeniesByAgent[name]...)
	for _, dir := range dirs.editDeny {
		if dir == "" || strings.ContainsAny(dir, "*?") || strings.ContainsFunc(dir, unicode.IsControl) {
			return directoryRules{}, fmt.Errorf("agentfm: agent %q edit directory %q must not be empty or contain controls or wildcard characters", name, dir)
		}
	}
	for _, paths := range [][]string{dirs.allow, dirs.deny} {
		for _, dir := range paths {
			if !filepath.IsAbs(dir) || strings.ContainsAny(dir, "*?") || strings.ContainsFunc(dir, unicode.IsControl) {
				return directoryRules{}, fmt.Errorf("agentfm: agent %q permission directory %q must be an absolute path without controls or wildcard characters", name, dir)
			}
		}
	}

	return dirs, nil
}

func resolveOverrides(name string, content []byte, tool string, ctx *RenderContext, h *Homonto) (ModelSpec, directoryRules, error) {
	if ctx == nil {
		// Catalog-only renders need no installed model.
		return ModelSpec{}, directoryRules{}, nil
	}
	if ctx.ExpertWorkers[name] {
		if err := ValidateExpertWorker(content); err != nil {
			return ModelSpec{}, directoryRules{}, err
		}
	}

	spec := ctx.Overrides[name]
	// Claude Code agents without a model inherit the session's model.
	if tool == "opencode" && spec.Model == "" {
		return ModelSpec{}, directoryRules{}, fmt.Errorf("agentfm: agent %q has no model for tool %s; [subagents.%s.%s] model is required", name, tool, name, tool)
	}
	dirs, err := ctx.directoryRules(name)
	if err != nil {
		return ModelSpec{}, directoryRules{}, err
	}
	for _, value := range []string{spec.Model, spec.Variant} {
		if strings.ContainsFunc(value, func(r rune) bool { return unicode.IsControl(r) || r == '\u2028' || r == '\u2029' }) {
			return ModelSpec{}, directoryRules{}, fmt.Errorf("agentfm: agent %q model/variant must not contain controls or line breaks", name)
		}
	}
	if spec.Steps != nil {
		if *spec.Steps <= 0 {
			return ModelSpec{}, directoryRules{}, fmt.Errorf("agentfm: agent %q steps must be positive", name)
		}
		h.Steps = *spec.Steps
	}

	ctx.resolveSpawn(name, h)
	return spec, dirs, nil
}

func (ctx *RenderContext) resolveSpawn(name string, h *Homonto) {
	if name == "homonto" && ctx.CoordinatorAgents != nil {
		h.Spawn = ctx.CoordinatorAgents
	} else if h.Spawn != nil {
		spawn := append([]string(nil), (*h.Spawn)...)
		for i, source := range spawn {
			if alias := ctx.Names[source]; alias != "" {
				spawn[i] = alias
			}
		}
		h.Spawn = &spawn
	}
}

func sharedFrontmatter(fm []byte, name, tool string, ctx *RenderContext) []string {
	// Preserve every frontmatter line except the homonto block and the mode line
	// (re-emitted per tool below).
	var kept []string
	hasName := false
	for _, ln := range stripHomontoBlock(fm) {
		if ctx != nil && ctx.Names[name] != "" && strings.HasPrefix(ln, "name:") {
			ln = fmt.Sprintf("name: %q", ctx.Names[name])
			hasName = true
		}
		if strings.HasPrefix(strings.TrimSpace(ln), "mode:") {
			continue
		}
		kept = append(kept, ln)
	}
	if (tool == "claude" || tool == "antigravity" || tool == "generic") && ctx != nil && ctx.ExpertWorkers[name] && !hasName {
		// Native agents require a name even if the package only
		// names its advisory roles in the manifest.
		kept = append(kept, fmt.Sprintf("name: %q", name))
	}

	return kept
}

func renderOpenCode(name string, h Homonto, spec ModelSpec, ctx *RenderContext, dirs directoryRules) ([]string, error) {
	var extra []string
	mode := "subagent"
	if h.Primary {
		mode = "primary"
	}
	extra = append(extra, "mode: "+mode)
	if spec.Model != "" {
		model := spec.Model
		if spec.Variant != "" {
			model += "#" + spec.Variant
		}
		extra = append(extra, fmt.Sprintf("model: %q", model))
	}
	if h.Steps > 0 {
		extra = append(extra, fmt.Sprintf("steps: %d", h.Steps))
	}
	if err := prepareBash(name, &h, &spec, ctx); err != nil {
		return nil, err
	}
	roles, err := BuiltinRoles()
	if err != nil {
		return nil, err
	}
	extra = append(extra, "permissions:")
	extra = append(extra, opencodePermissions(h, spec.BashAllowAdd, dirs)...)
	if role, builtin := roles[name]; builtin || (ctx != nil && ctx.ExpertWorkers[name]) {
		effect := "deny"
		if role.Coordinator && !h.ReadOnly && (h.Bash == nil || *h.Bash) {
			effect = "allow"
		}
		for _, tool := range []string{"homonto_status", "homonto_handoff", "homonto_read", "homonto_github_draft", "homonto_github_status", "homonto_github_publish", "homonto_github_read"} {
			grant := effect
			if strings.HasPrefix(tool, "homonto_github_") && (ctx == nil || !ctx.GitHubTools) {
				grant = "deny"
			}
			extra = append(extra, openCodeRule(tool, "*", grant))
		}
		if ctx != nil && ctx.GitHubTools {
			extra = append(extra, openCodeRule("homonto_scope", "*", effect))
		}
		if ctx != nil && ctx.Names["safeguard_fallback"] != "" {
			grant := effect
			if !ctx.FallbackTool {
				grant = "deny"
			}
			extra = append(extra, openCodeRule("homonto_safeguard", "*", grant))
		}
	}

	return extra, nil
}

func assembleAgent(name string, ctx *RenderContext, kept, extra []string, body []byte) ([]byte, error) {
	var b bytes.Buffer
	b.WriteString("---\n")
	for _, ln := range kept {
		b.WriteString(ln)
		b.WriteByte('\n')
	}
	for _, ln := range extra {
		b.WriteString(ln)
		b.WriteByte('\n')
	}
	b.WriteString("---\n")
	b.Write(body)
	if ctx != nil && name == "homonto" && ctx.CoordinatorContext != "" {
		b.WriteString("\n\n")
		b.WriteString(ctx.CoordinatorContext)
	}
	if ctx != nil && ctx.Names[name] != "" {
		if err := ValidateInstalledName(ctx.Names[name], b.Bytes()); err != nil {
			return nil, fmt.Errorf("agentfm: agent %q alias projection: %w", name, err)
		}
	}
	return b.Bytes(), nil
}

// prepareBash applies the shell-proxy and wrapper rules every harness's
// render shares before the agent's shell rules are serialized.
func prepareBash(name string, h *Homonto, spec *ModelSpec, ctx *RenderContext) error {
	if h.Bash != nil && !*h.Bash && (len(spec.BashAllowAdd) > 0 || len(h.BashDeny) > 0) {
		return fmt.Errorf("agentfm: agent %q declares bash: false but carries bash_allow_add/bash_deny entries; a denied agent cannot gain exact allows or denies", name)
	}
	if ctx != nil && ctx.ShellProxy == "rtk" && (h.Bash == nil || *h.Bash) {
		h.BashAllow = rtkPatterns(h.BashAllow, false)
		spec.BashAllowAdd = rtkPatterns(spec.BashAllowAdd, false)
		if name == "homonto" {
			h.BashAllow = append(h.BashAllow, "rtk *")
		}
	}
	// Known wrappers must not evade protected prompts or a trusted-shell
	// deny just because RTK is not configured as the shell proxy.
	h.BashAsk = rtkPatterns(h.BashAsk, true)
	if h.BashDefault == "allow" || (ctx != nil && ctx.ShellProxy == "rtk") {
		h.BashDeny = rtkPatterns(h.BashDeny, true)
	}
	return nil
}

// PolicyRule is one shell rule: a wildcard pattern over the whole command
// and its action (allow, ask or deny). The last matching rule wins.
type PolicyRule struct {
	Pattern string `json:"pattern"`
	Action  string `json:"action"`
}

// bashRules is the agent's ordered shell rules, each pattern at its last
// position, or nil when the agent declares none. Every harness that enforces
// shell rules evaluates exactly this sequence.
func bashRules(h Homonto, additions []string) []PolicyRule {
	if h.BashDefault == "" && len(h.BashAllow) == 0 && len(additions) == 0 && len(h.BashAsk) == 0 && len(h.BashDeny) == 0 {
		return nil
	}
	// Build the last-match-wins sequence before removing repeated patterns.
	baseline := "ask"
	if h.BashDefault == "allow" {
		baseline = "allow"
	}
	rules := []PolicyRule{{"*", baseline}}
	addRules := func(action string, patterns []string) {
		for _, pattern := range patterns {
			if strings.TrimSpace(pattern) != "" {
				rules = append(rules, PolicyRule{pattern, action})
			}
		}
	}
	addRules("allow", h.BashAllow)
	addRules("allow", additions)
	addRules("ask", h.BashAsk)
	// Guards follow allows so a request containing "git status; curl ..."
	// re-asks despite matching "git status*". If the host requests each
	// parsed command separately, each receives its own matching rule.
	if h.BashDefault != "allow" {
		addRules("ask", bashCompositionGuards)
	}
	// Explicit denies render LAST, including after user additions: bypass
	// requests are single commands, not shell composition guards can catch.
	addRules("deny", h.BashDeny)
	// Keep each key at its LAST position, not just its last action at the
	// first position: a later overlapping glob could otherwise override it.
	last := map[string]int{}
	for i, r := range rules {
		last[r.Pattern] = i
	}
	out := make([]PolicyRule, 0, len(last))
	for i, r := range rules {
		if last[r.Pattern] == i {
			out = append(out, r)
		}
	}
	return out
}

// rtkPatterns preserves originals. Allows use only known equivalent native
// command families; other executables use literal passthrough. Restrictions
// mirror both forms even for wildcard executables, since they grant nothing.
func rtkPatterns(commands []string, restrict bool) []string {
	patterns := append([]string(nil), commands...)
	for _, command := range commands {
		words := strings.Fields(command)
		if len(words) == 0 || words[0] == "rtk" {
			continue
		}
		// A grant must have a literal executable prefix; never derive "rtk proxy *".
		if !restrict && strings.ContainsAny(words[0][:1], "*?") {
			continue
		}
		native := false
		// Inspected RTK command families. Names such as test, run, read, and
		// lint have different semantics in RTK and must NOT be mirrored natively.
		switch words[0] {
		case "git", "go", "cargo", "npm", "pnpm", "pytest", "gh", "ls":
			native = true
		}
		if restrict || native {
			patterns = append(patterns, "rtk "+command)
		}
		patterns = append(patterns, "rtk proxy "+command)
	}
	return patterns
}

// bashCompositionGuards re-ask when a permission request contains shell
// composition: separators, pipes, substitutions, redirection, or newlines.
// The host may instead request parsed commands independently; these guards
// do not imply that every compound shell invocation prompts.
var bashCompositionGuards = []string{
	"*;*", "*&&*", "*||*", "*|*", "*$(*", "*`*", "*>*", "*<*", "*\n*",
}

func openCodeRule(action, resource, effect string) string {
	return fmt.Sprintf(`  - {action: %s, resource: %q, effect: %s}`, action, resource, effect)
}

// OpenCode 2 takes an ordered list. The last matching rule wins.
func opencodePermissions(h Homonto, additions []string, dirs directoryRules) []string {
	var lines []string
	add := func(action, resource, effect string) {
		lines = append(lines, openCodeRule(action, resource, effect))
	}
	if h.ReadOnly {
		add("edit", "*", "deny")
	} else if len(dirs.editDeny) > 0 {
		// Add only record denies; preserve inherited edit asks and restrictions.
		for _, pattern := range directoryPatterns(dirs.editDeny) {
			add("edit", pattern, "deny")
		}
	}
	if h.Bash != nil && !*h.Bash {
		add("shell", "*", "deny")
	} else if rules := bashRules(h, additions); rules != nil {
		for _, r := range rules {
			add("shell", r.Pattern, r.Action)
		}
	}
	if h.Network != nil {
		action := "deny"
		if *h.Network {
			action = "allow"
		}
		add("webfetch", "*", action)
		add("websearch", "*", action)
	}

	if dirs.scoped {
		lines = append(lines, externalDirectoryRules(dirs)...)
	}
	// dialogs is enforced both ways: an agent whose protocol is "return a
	// Questions: section, never prompt" must actually be unable to prompt —
	// omitting the line would leave OpenCode's default (available) in place
	// and the intent silently unenforced.
	if h.Dialogs {
		add("question", "*", "allow")
	} else {
		add("question", "*", "deny")
	}
	if h.Spawn != nil {
		add("subagent", "*", "deny")
		for _, a := range *h.Spawn {
			add("subagent", a, "allow")
		}
	}
	return lines
}

// Sort before normalizing so equivalent paths retain the original rule order.
func directoryPatterns(paths []string) []string {
	sorted := append([]string(nil), paths...)
	sort.Strings(sorted)
	seen := map[string]bool{}
	var patterns []string
	for _, dir := range sorted {
		pattern := filepath.ToSlash(filepath.Join(filepath.Clean(dir), "**"))
		if !seen[pattern] {
			patterns = append(patterns, pattern)
			seen[pattern] = true
		}
	}
	return patterns
}

func externalDirectoryRules(dirs directoryRules) []string {
	// Agent rules override inherited global permissions. Deny everything
	// outside the declared paths before re-allowing those trusted roots.
	lines := []string{openCodeRule("external_directory", "*", "deny")}
	denied := map[string]bool{}
	for _, dir := range dirs.deny {
		denied[filepath.ToSlash(filepath.Join(filepath.Clean(dir), "**"))] = true
	}
	for _, pattern := range directoryPatterns(dirs.allow) {
		if !denied[pattern] {
			lines = append(lines, openCodeRule("external_directory", pattern, "allow"))
		}
	}
	patterns := make([]string, 0, len(denied))
	for pattern := range denied {
		patterns = append(patterns, pattern)
	}
	sort.Strings(patterns)
	for _, pattern := range patterns {
		lines = append(lines, openCodeRule("external_directory", pattern, "deny"))
	}

	return lines
}

// split separates content into its frontmatter lines and the remaining body.
// ok is false when content does not open with a `---` frontmatter fence.
func split(content []byte) (fm []byte, body []byte, ok bool) {
	first, rest, found := bytes.Cut(content, []byte("\n"))
	if !found || string(bytes.TrimSuffix(first, []byte("\r"))) != "---" {
		return nil, nil, false
	}
	for offset := 0; offset < len(rest); {
		line, remaining, newline := bytes.Cut(rest[offset:], []byte("\n"))
		if string(bytes.TrimSuffix(line, []byte("\r"))) == "---" {
			fm = bytes.ReplaceAll(rest[:offset], []byte("\r\n"), []byte("\n"))
			return bytes.TrimSuffix(fm, []byte("\n")), remaining, true
		}
		if !newline {
			break
		}
		offset += len(line) + 1
	}
	return nil, nil, false
}

// resolveYAMLAlias follows references without rewriting the syntax tree. Invalid
// alias chains return nil; the caller still validates the target's kind and tag.
func resolveYAMLAlias(node *yaml.Node) *yaml.Node {
	seen := map[*yaml.Node]bool{}
	for node != nil && node.Kind == yaml.AliasNode {
		if seen[node] {
			return nil
		}
		seen[node] = true
		node = node.Alias
	}
	return node
}

// parseHomonto reads the `homonto:` block from frontmatter YAML. It returns the
// parsed block, whether a block was present at all, and a parse error if the
// block exists but is malformed. The two outcomes a caller must distinguish —
// "no block, project verbatim" vs "block present but unparseable, fail loudly" —
// are surfaced as (zero, false, nil) and (zero, false, err) respectively.
func parseHomonto(fm []byte) (Homonto, bool, error) {
	if bytes.ContainsRune(fm, '\r') {
		return Homonto{}, false, fmt.Errorf("frontmatter must use LF or CRLF line endings, not bare CR")
	}
	var raw map[string]yaml.Node
	if err := yaml.Unmarshal(fm, &raw); err != nil {
		return Homonto{}, false, err
	}
	node, present := raw["homonto"]
	if !present {
		return Homonto{}, false, nil
	}
	if node.Tag == "!!null" {
		return Homonto{}, false, fmt.Errorf("homonto block must not be null")
	}
	if node.Kind != yaml.MappingNode {
		return Homonto{}, false, fmt.Errorf("homonto block must be an object")
	}
	allowed := map[string]bool{
		"read_only": true, "bash": true, "network": true, "bash_allow": true,
		"bash_default": true, "bash_ask": true, "bash_deny": true, "dialogs": true, "spawn": true, "primary": true,
		"steps": true,
	}
	hasBashDefault := false
	for i := 0; i < len(node.Content); i += 2 {
		key := node.Content[i].Value
		if !allowed[key] {
			return Homonto{}, false, fmt.Errorf("homonto block has unknown capability %q", key)
		}
		value := node.Content[i+1]
		// yaml.v3 coerces scalar numbers/bools into strings and accepts null.
		// Check shell policy nodes before decoding so malformed rules fail closed.
		switch key {
		case "bash_default":
			hasBashDefault = true
			value = resolveYAMLAlias(value)
			if value == nil || value.Kind != yaml.ScalarNode || value.Tag != "!!str" || (value.Value != "" && value.Value != "allow" && value.Value != "ask") {
				return Homonto{}, false, fmt.Errorf("homonto bash_default must be a string: allow or ask (or empty for guarded behavior)")
			}
		case "bash_allow", "bash_ask", "bash_deny":
			value = resolveYAMLAlias(value)
			if value == nil || value.Kind != yaml.SequenceNode {
				return Homonto{}, false, fmt.Errorf("homonto %s must be a list of command strings", key)
			}
			for _, item := range value.Content {
				item = resolveYAMLAlias(item)
				if item == nil || item.Kind != yaml.ScalarNode || item.Tag != "!!str" || strings.TrimSpace(item.Value) == "" {
					return Homonto{}, false, fmt.Errorf("homonto %s entries must be non-empty command strings", key)
				}
			}
		}
	}
	var doc struct {
		Homonto *Homonto `yaml:"homonto"`
	}
	if err := yaml.Unmarshal(fm, &doc); err != nil {
		return Homonto{}, false, err
	}
	if doc.Homonto == nil {
		return Homonto{}, false, fmt.Errorf("homonto block must be an object")
	}
	for i := 0; i < len(node.Content); i += 2 {
		if node.Content[i].Value == "steps" && doc.Homonto.Steps <= 0 {
			return Homonto{}, false, fmt.Errorf("homonto steps must be positive")
		}
	}
	if h := doc.Homonto; h.Bash != nil && !*h.Bash && (hasBashDefault || len(h.BashAllow) > 0 || len(h.BashAsk) > 0 || len(h.BashDeny) > 0) {
		return Homonto{}, false, fmt.Errorf("homonto bash: false contradicts bash_default or bash_allow/bash_ask/bash_deny entries")
	}
	if doc.Homonto.ReadOnly && doc.Homonto.BashDefault == "allow" {
		return Homonto{}, false, fmt.Errorf("homonto read_only: true contradicts bash_default: allow")
	}
	return *doc.Homonto, true, nil
}

// stripHomontoBlock returns the frontmatter lines with the `homonto:` key and its
// indented child lines removed, and comment-only lines dropped (the catalog's
// homonto comments are maintainer notes that must not leak into the already-
// rendered projected file). Every other line is preserved verbatim.
func stripHomontoBlock(fm []byte) []string {
	var out []string
	lines := strings.Split(string(fm), "\n")
	skipping := false
	for _, ln := range lines {
		if skipping {
			// Child lines of the block are indented; the first non-indented,
			// non-blank line ends the block.
			if strings.TrimSpace(ln) == "" || ln[0] == ' ' || ln[0] == '\t' {
				continue
			}
			skipping = false
		}
		if ln == "homonto:" || strings.HasPrefix(ln, "homonto:") {
			skipping = true
			continue
		}
		if strings.HasPrefix(strings.TrimSpace(ln), "#") {
			continue
		}
		out = append(out, ln)
	}
	return out
}
