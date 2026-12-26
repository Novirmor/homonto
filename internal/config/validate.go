package config

import (
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strings"

	"github.com/Novirmor/homonto/internal/catalog"
	"github.com/Novirmor/homonto/internal/remote"
)

// validate rejects a config that would project nothing or corrupt a tool file.
// One section per helper, run in a fixed order so which error wins is
// deterministic even for a config with several problems.
func validate(c *Config) error {
	// The harness list comes first: load already copied it into omitted
	// targets, so an unknown harness must be named as such, not as a target.
	if err := validateHarnesses(c); err != nil {
		return err
	}
	if err := validateWorkflow(c); err != nil {
		return err
	}
	// Legacy [models.<tool>.<tier>] tables were removed (D2 — no more tier
	// routing). The TOML decoder populates the Models field on Config as a
	// detector (pelletier/go-toml/v2 cannot write to unexported fields, so the
	// field is exported but its type private); reject any non-empty value
	// naming the offender, so a config edited for the tier system fails loudly
	// instead of silently losing its model declarations.
	if err := rejectLegacyModels(c.Models); err != nil {
		return err
	}
	if err := validateTooling(c.Tooling); err != nil {
		return err
	}
	if err := validateTmp(c); err != nil {
		return err
	}
	if err := validateResources("skills", c.Skills); err != nil {
		return err
	}
	if err := validateResources("commands", c.Commands); err != nil {
		return err
	}
	if err := validatePackages(c); err != nil {
		return err
	}
	if err := validateSubagents(c.Subagents); err != nil {
		return err
	}
	if err := validateRepos(c); err != nil {
		return err
	}
	if err := validateIntegration(c); err != nil {
		return err
	}
	if err := validateRepoTargets(c); err != nil {
		return err
	}
	if err := validateModels(c); err != nil {
		return err
	}
	if err := validateMCPs(c); err != nil {
		return err
	}
	if err := validatePlugins(c); err != nil {
		return err
	}
	return validateSettingsAndTUI(c)
}

func validateWorkflow(c *Config) error {
	for _, policy := range []struct {
		name  string
		value *string
	}{
		{"workflow.final_skeptic", c.Workflow.FinalSkeptic},
		{"workflow.final_skeptic_by_engine.to", c.Workflow.FinalSkepticByEngine.To},
		{"workflow.final_skeptic_by_engine.onto", c.Workflow.FinalSkepticByEngine.Onto},
		{"workflow.final_skeptic_by_engine.no", c.Workflow.FinalSkepticByEngine.No},
	} {
		if policy.value != nil && *policy.value != "off" && *policy.value != "one" && *policy.value != "two" && *policy.value != "auto" {
			return fmt.Errorf("parse config: %s %q must be off, one, two, or auto", policy.name, *policy.value)
		}
	}
	if c.SchemaVersion >= 2 {
		if c.Workflow.Git != "" && c.Workflow.Git != "existing" && c.Workflow.Git != "managed" {
			return fmt.Errorf("parse config: workflow.git %q must be 'existing' or 'managed'", c.Workflow.Git)
		}
		// Filesystem-aware layout validation is shared with the workflow CLIs.
		return nil
	}
	root := strings.TrimSpace(c.Workflow.Root)
	if root == "" {
		return nil
	}
	clean := filepath.Clean(root)
	if filepath.IsAbs(root) || clean == "." || root == string(filepath.Separator) || strings.Contains(root, `\`) {
		return fmt.Errorf("parse config: workflow.root %q must be a relative path below the configuration repository", c.Workflow.Root)
	}
	if clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
		return fmt.Errorf("parse config: workflow.root %q must remain below the configuration repository", c.Workflow.Root)
	}
	c.Workflow.Root = clean
	return nil
}

// validatePackages checks workflow, engine and expert source rules. A declaration
// cannot occupy multiple namespaces: model selection is dynamic, but a catalog
// package has one role.
func validatePackages(c *Config) error {
	if err := c.validateExperts(); err != nil {
		return err
	}
	for _, name := range slices.Sorted(maps.Keys(c.Workflows)) {
		if _, duplicate := c.Engines[name]; duplicate {
			return fmt.Errorf("parse config: %q is declared as both a workflow and an engine", name)
		}
	}
	if err := validateFrameworkResources("workflows", c.Workflows); err != nil {
		return err
	}
	if err := validateFrameworkResources("engines", c.Engines); err != nil {
		return err
	}
	return validateBuiltinPackageKinds(c)
}

// validateBuiltinPackageKinds makes the public split semantic rather than a
// set of aliases: bundled workflows, engines and experts retain their role.
// Local and remote packages carry their kind in their own manifest
// and are checked when that manifest is loaded for expansion.
func validateBuiltinPackageKinds(c *Config) error {
	cl, err := loadedCatalog()
	if err != nil {
		return err
	}
	return validatePackageKinds(c, cl, true)
}

func validatePackageKinds(c *Config, cl *catalog.Catalog, builtinOnly bool) error {
	for _, group := range []struct {
		kind      string
		resources map[string]Resource
	}{{"workflow", c.Workflows}, {"engine", c.Engines}, {"expert", c.ExpertPackages()}} {
		for _, name := range sortedKeys(group.resources) {
			r := group.resources[name]
			if builtinOnly && !strings.HasPrefix(r.Source, "builtin:") {
				continue
			}
			catalogName, expandable := PackageCatalogName(name, r.Source)
			if !expandable {
				continue
			}
			pkg, known := cl.Framework(catalogName)
			if group.kind == "expert" && !known {
				return fmt.Errorf("parse config: experts.%s: unknown expert package %q", name, catalogName)
			}
			if known && (pkg.Kind != "" || group.kind == "expert") && pkg.Kind != group.kind {
				return fmt.Errorf("parse config: %s.%s source %q is %s, not %s", group.kind+"s", name, r.Source, article(pkg.Kind), article(group.kind))
			}
		}
	}
	return nil
}

func article(noun string) string {
	if strings.HasPrefix(noun, "a") || strings.HasPrefix(noun, "e") || strings.HasPrefix(noun, "i") || strings.HasPrefix(noun, "o") || strings.HasPrefix(noun, "u") {
		return "an " + noun
	}
	return "a " + noun
}

// validateRepos checks the shape of every [repos] entry: a plain name usable
// as an identifier (later stages key per-repo state and plan labels on it),
// a non-empty path, and no two names sharing one raw path. Existence and
// git-worktree checks need the filesystem and run in Load, where the config
// file's directory (the base for relative paths) is known.
func validateRepos(c *Config) error {
	names := sortedKeys(c.Repos)
	for _, name := range names {
		if name == "" || name == "." || name == ".." || strings.ContainsAny(name, `/\`) || name != filepath.Base(name) {
			return fmt.Errorf("parse config: repos entry %q is not a plain name", name)
		}
		if err := validateKey("repos", name); err != nil {
			return err
		}
		p := strings.TrimSpace(c.Repos[name])
		if p == "" {
			return fmt.Errorf("parse config: repos.%s has an empty path", name)
		}
		c.Repos[name] = p
	}
	seen := map[string]string{} // raw path -> first name
	for _, name := range names {
		p := c.Repos[name]
		if prev, dup := seen[p]; dup {
			return fmt.Errorf("parse config: repos.%s and repos.%s share path %q; one entry per repository", name, prev, p)
		}
		seen[p] = name
	}
	return nil
}

// validateRepoTargets checks every repo = "<name>" declaration (ADR 0024
// stage 2): the name must be declared under [repos], the resource must be
// project-scoped (a repo-targeted user-scope resource would mean one repo's
// name in every session's global config — exactly what scoping prevents), and
// frameworks do not take repo at all (their projection is config-repo only).
func validateRepoTargets(c *Config) error {
	declared := func(name string) bool { _, ok := c.Repos[name]; return ok }
	check := func(label, repo, scope string, isProject bool) error {
		if repo == "" {
			return nil
		}
		if !declared(repo) {
			return fmt.Errorf("parse config: %s repo %q is not declared under [repos]", label, repo)
		}
		if !isProject {
			return fmt.Errorf("parse config: %s repo %q requires scope = \"project\" — a repo-targeted resource projects into that repository's .opencode/, which only project scope reaches", label, repo)
		}
		return nil
	}
	// Deterministic walks so a config failing several rules names the same
	// offender every run.
	for _, name := range sortedKeys(c.Skills) {
		r := c.Skills[name]
		if err := check("skills."+name, r.Repo, r.Scope, r.Scope == "project"); err != nil {
			return err
		}
	}
	for _, name := range sortedKeys(c.Commands) {
		r := c.Commands[name]
		if err := check("commands."+name, r.Repo, r.Scope, r.Scope == "project"); err != nil {
			return err
		}
	}
	for _, name := range sortedKeys(c.Subagents) {
		s := c.Subagents[name]
		if err := check("subagents."+name, s.Repo, s.Scope, s.ScopeOrDefault() == "project"); err != nil {
			return err
		}
	}
	for _, name := range sortedKeys(c.Packages) {
		if r := c.Packages[name]; r.Repo != "" {
			table := "workflows"
			if _, ok := c.Engines[name]; ok {
				table = "engines"
			}
			if _, ok := c.Experts[name]; ok {
				table = "experts"
			}
			return fmt.Errorf("parse config: %s.%s repo %q — workflows and engines project into the config repository only; declare their skills/commands/subagents per repo instead", table, name, r.Repo)
		}
	}
	return nil
}

// sortedKeys keeps the first validation error deterministic across runs.
func sortedKeys[V any](m map[string]V) []string {
	return slices.Sorted(maps.Keys(m))
}

// validateMCPs rejects any [mcps.*] table: MCP servers are bring-your-own
// (ADR 0085), so a declaration would silently project nothing.
func validateMCPs(c *Config) error {
	if c.MCPs == nil {
		return nil
	}
	names := sortedKeys(c.MCPs)
	label := "mcps"
	if len(names) > 0 {
		label = "mcps." + names[0]
	}
	return fmt.Errorf("parse config: %s — homonto no longer manages MCP servers (ADR 0085); configure them in OpenCode's opencode.jsonc and delete the [mcps.*] tables. Servers an earlier apply wrote stay in place and are yours", label)
}

// validatePlugins rejects plugin declarations that would collide or silently
// project nothing, for both [plugins.claude] and [plugins.opencode].
func validatePlugins(c *Config) error {
	// Reject obsolete bridge declarations before planning project links.
	if bridge := c.Integrations.OpenCode.WorkflowBridge; bridge != nil && *bridge {
		return fmt.Errorf("parse config: integrations.opencode.workflow_bridge — the OpenCode 1 workflow bridge was removed; delete the key and use [plugins.opencode.homonto] (on by default with onto, to, or h)")
	}
	for _, name := range sortedKeys(c.Plugins.OpenCode) {
		plugin := c.Plugins.OpenCode[name]
		if plugin.IsEnabled() && plugin.Source == "homonto-workflow" {
			return fmt.Errorf("parse config: plugins.opencode.%s source homonto-workflow — the OpenCode 1 workflow plugin was removed; declare [plugins.opencode.homonto] instead", name)
		}
	}
	if err := validateOwnOpenCodePlugins(c); err != nil {
		return err
	}
	for _, tool := range []struct {
		name string
		m    map[string]Plugin
	}{
		{"plugins.opencode", c.Plugins.OpenCode},
	} {
		// Both adapters project keyed by source, so two decl names sharing a
		// source would collide on one projected key with last-writer-wins over
		// random map iteration order — a non-deterministic plan. Reject it.
		seenSource := map[string]string{} // source -> first decl name
		for _, declName := range sortedKeys(tool.m) {
			pl := tool.m[declName]
			if err := validateKey(tool.name, declName); err != nil {
				return err
			}
			// A plugin with no source projects nothing (no enabledPlugins key /
			// no plugin-array value), so a declared plugin would silently do
			// nothing. Fail fast naming the plugin.
			if strings.TrimSpace(pl.Source) == "" {
				return fmt.Errorf("parse config: %s plugin %q has an empty source", tool.name, declName)
			}
			// homonto owns string memberships, never package/options objects.
			if tool.name == "plugins.opencode" && len(pl.Config) > 0 {
				return fmt.Errorf("parse config: %s plugin %q declares config; homonto manages string entries only; configure package and options directly in opencode.jsonc instead", tool.name, declName)
			}
			if prev, dup := seenSource[pl.Source]; dup {
				return fmt.Errorf("parse config: %s plugins %q and %q share source %q", tool.name, prev, declName, pl.Source)
			}
			seenSource[pl.Source] = declName
		}
	}
	return nil
}

// validateSettingsAndTUI keeps plugins and user-owned MCP servers out of settings.
func validateSettingsAndTUI(c *Config) error {
	for _, k := range slices.Sorted(maps.Keys(c.Settings.OpenCode)) {
		if err := validateKey("settings.opencode", k); err != nil {
			return err
		}
		if k == "plugins" || k == "plugin" {
			return fmt.Errorf("parse config: settings.opencode key %q is reserved; use [plugins.opencode]", k)
		}
		if k == "mcp" {
			return fmt.Errorf("parse config: settings.opencode key \"mcp\" is not accepted: MCP servers are bring-your-own (ADR 0085); configure them in OpenCode's opencode.jsonc")
		}
		if k == "model_variant" {
			return fmt.Errorf("parse config: settings.opencode key %q is unsupported by OpenCode; configure variant on an agent instead", k)
		}
	}
	_, err := OpenCodeCLISettings(c.TUI.OpenCode)
	return err
}

// Load reads, parses, and validates a homonto.toml file into a Config. It runs
// the decode → migrate → normalize → validate pipeline, failing closed on the
// first malformed or unsupported declaration.
// validateKey rejects names unusable as literal JSON object keys: empty, or
// index-like (all digits, or "-" followed by digits — sjson array semantics).
func validateKey(kind, name string) error {
	if name == "" {
		return fmt.Errorf("parse config: %s entry %q is empty", kind, name)
	}
	if indexLike(name) {
		return fmt.Errorf("parse config: %s entry %q would be treated as a JSON array index and corrupt the target file; rename it", kind, name)
	}
	return nil
}

// validateResources checks name, scope, source, and targets for every declared
// resource of a given kind (frameworks, skills, commands, subagents).
func validateResources(kind string, resources map[string]Resource) error {
	for _, name := range slices.Sorted(maps.Keys(resources)) {
		r := resources[name]
		if err := validateResourceName(kind, name); err != nil {
			return err
		}
		label := kind + "." + name
		switch r.Scope {
		case "user", "project":
			// ok
		case "":
			return fmt.Errorf("parse config: %s is missing required scope; valid values are \"user\" and \"project\"", label)
		default:
			return fmt.Errorf("parse config: %s scope %q is invalid; valid values are \"user\" and \"project\"", label, r.Scope)
		}
		if strings.HasPrefix(r.Source, "local:") {
			return fmt.Errorf("parse config: %s source %q — your own %s are bring-your-own (ADR 0085); put them in OpenCode's .opencode/%s or ~/.config/opencode/%s and delete the table. A link an earlier apply created stays in place and is yours", label, r.Source, kind, ownDir(kind), ownDir(kind))
		}
		if err := validateSource(label, r.Source, r.Digest, false); err != nil {
			return err
		}
		for _, target := range r.Targets {
			if err := validateTarget(label, target); err != nil {
				return err
			}
		}
	}
	return nil
}

// ownDir names OpenCode's directory for a bring-your-own resource kind.
func ownDir(kind string) string {
	if kind == "commands" {
		return "command"
	}
	return kind
}

// validateFrameworkResources validates [workflows.X] or [engines.X] entries. A package
// source must be builtin:<name> (expanded from the embedded catalog),
// local:<path> (a local framework root resolved relative to the config dir), or
// remote:<url> (a framework root fetched through the trust pipeline, which
// REQUIRES a sha256 digest pin). Unlike skills/commands, a local FRAMEWORK
// source MAY carry path components, so the plain-name guard is deliberately not
// applied here. A bare name or a typo expands nothing and is rejected loudly
// (F35); a digest on a builtin/local source is a no-op and rejected.
func validateFrameworkResources(kind string, resources map[string]Resource) error {
	for _, name := range slices.Sorted(maps.Keys(resources)) {
		r := resources[name]
		if err := validateResourceName(kind, name); err != nil {
			return err
		}
		label := kind + "." + name
		switch r.Scope {
		case "user", "project":
			// ok
		case "":
			return fmt.Errorf("parse config: %s is missing required scope; valid values are \"user\" and \"project\"", label)
		default:
			return fmt.Errorf("parse config: %s scope %q is invalid; valid values are \"user\" and \"project\"", label, r.Scope)
		}
		// A remote: framework installs through the same trust pipeline as a remote
		// subagent, so it REQUIRES a valid sha256 digest pin (parsed here so a
		// malformed remote framework fails at load, mirroring remote subagents).
		// builtin:/local: keep their existing rule: a digest on them is a no-op and
		// rejected.
		if remote.IsRemoteSource(r.Source) {
			if _, err := remote.ParseRemoteSource(r.Source); err != nil {
				return fmt.Errorf("parse config: %s: %w", label, err)
			}
			if r.Digest == "" {
				return fmt.Errorf("parse config: %s remote source %q requires a digest = \"sha256:<hex>\" pin", label, r.Source)
			}
			if _, err := remote.ParseDigest(r.Digest); err != nil {
				return fmt.Errorf("parse config: %s: %w", label, err)
			}
			for _, target := range r.Targets {
				if err := validateTarget(label, target); err != nil {
					return err
				}
			}
			continue
		}
		if r.Digest != "" {
			return fmt.Errorf("parse config: %s digest is only valid on a remote: source", label)
		}
		builtinOK := strings.HasPrefix(r.Source, "builtin:") && strings.TrimPrefix(r.Source, "builtin:") != ""
		localOK := strings.HasPrefix(r.Source, "local:") && strings.TrimPrefix(r.Source, "local:") != ""
		if !builtinOK && !localOK {
			return fmt.Errorf("parse config: %s source %q must be a builtin:<name>, local:<path>, or remote:<url> source (another source would expand nothing)", label, r.Source)
		}
		for _, target := range r.Targets {
			if err := validateTarget(label, target); err != nil {
				return err
			}
		}
	}
	return nil
}

// validateLocalPlainName rejects a local: source that is not a plain name (no
// `.`/`..`/path separators), so it can never resolve/link/materialize a file
// outside the provider root. It is a no-op for non-local sources. Shared by
// validateResources (skills/commands) and validateSubagents so the two paths
// cannot drift.
func validateLocalPlainName(label, source string) error {
	src, ok := strings.CutPrefix(source, "local:")
	if !ok {
		return nil
	}
	if src == "" || src == "." || src == ".." || strings.ContainsAny(src, `/\`) || src != filepath.Base(src) {
		return fmt.Errorf("parse config: %s local source %q must be a plain name (no path components)", label, source)
	}
	return nil
}

// validateSubagents checks each [subagents.<name>]: a valid name, a builtin/local
// source, known targets, a user|project scope (already normalized to project when
// omitted), and a mode of link. copy is reserved for the forthcoming copy-mode
// projection and rejected until that lands, so the field is never a silent no-op.
func validateSubagents(subagents map[string]Subagent) error {
	for _, name := range slices.Sorted(maps.Keys(subagents)) {
		s := subagents[name]
		if err := validateResourceName("subagents", name); err != nil {
			return err
		}
		label := "subagents." + name
		// A tune-only entry ([subagents.<name>.<tool>] with no source) retunes an
		// agent a framework already declared, so the declaration rules — source,
		// scope, local-name safety — are not its to satisfy. Its model blocks are
		// still validated, by validateSubagentOverrides.
		if s.IsTuneOnly() {
			if s.Scope != "" || s.Repo != "" || s.Mode != "" || s.Version != "" || s.Digest != "" || len(s.Targets) > 0 {
				return fmt.Errorf("parse config: %s is tune-only; scope, repo, mode, version, digest and targets would be ignored; remove them or declare a source", label)
			}
			continue
		}
		switch s.Scope {
		case "user", "project":
			// ok (empty was normalized to project at load)
		default:
			return fmt.Errorf("parse config: %s scope %q is invalid; valid values are \"user\" and \"project\"", label, s.Scope)
		}
		if err := validateSource(label, s.Source, s.Digest, true); err != nil {
			return err
		}
		// A local: source is resolved to a file by name; reject a path-traversal
		// name so it cannot read/link outside the provider root.
		if err := validateLocalPlainName(label, s.Source); err != nil {
			return err
		}
		for _, target := range s.Targets {
			if err := validateTarget(label, target); err != nil {
				return err
			}
		}
		switch s.Mode {
		case "", "link", "copy":
			// ok — link projects a symlink, copy projects a managed content file
		default:
			return fmt.Errorf("parse config: %s mode %q is invalid; valid values are \"link\" and \"copy\"", label, s.Mode)
		}
	}
	return nil
}

// isResourceTarget reports a valid target for skills, commands, subagents and
// packages: a harness homonto projects to. The codex pilot's value is
// rejected by validateTarget with a migration message.
func isResourceTarget(t string) bool { return slices.Contains(harnessIDs, t) }

// validateTarget rejects one target value for a managed resource, naming the
// removed tools separately from an unknown one so a stale config gets a
// migration message instead of a typo report.
func validateTarget(label, target string) error {
	switch target {
	case "codex":
		return fmt.Errorf("parse config: %s targets \"codex\", but the codex pilot was removed in v0.13.0; remove the target", label)
	}
	if !isResourceTarget(target) {
		return fmt.Errorf("parse config: %s targets unknown tool %q; valid targets are \"opencode\", \"claude\", and \"antigravity\"", label, target)
	}
	return nil
}

func validateResourceName(kind, name string) error {
	if name == "" || name == "." || name == ".." || strings.ContainsAny(name, `/\`) || name != filepath.Base(name) {
		return fmt.Errorf("parse config: %s entry %q is not a plain name", kind, name)
	}
	return validateKey(kind, name)
}

func validSource(source string) bool {
	for _, prefix := range []string{"builtin:", "local:"} {
		if strings.HasPrefix(source, prefix) && strings.TrimPrefix(source, prefix) != "" {
			return true
		}
	}
	return false
}

// validateSource accepts builtin:/local: sources unchanged, and a remote:
// source only when allowRemote is set (subagents only today), it parses, and it
// carries a well-formed sha256 digest pin. A non-remote source carrying a digest
// is rejected as unexpected so the field is never a silent no-op.
func validateSource(label, source, digest string, allowRemote bool) error {
	if remote.IsRemoteSource(source) {
		if !allowRemote {
			return fmt.Errorf("parse config: %s remote sources are only supported for subagents", label)
		}
		if _, err := remote.ParseRemoteSource(source); err != nil {
			return fmt.Errorf("parse config: %s: %w", label, err)
		}
		if digest == "" {
			return fmt.Errorf("parse config: %s remote source %q requires a digest = \"sha256:<hex>\" pin", label, source)
		}
		if _, err := remote.ParseDigest(digest); err != nil {
			return fmt.Errorf("parse config: %s: %w", label, err)
		}
		return nil
	}
	if digest != "" {
		return fmt.Errorf("parse config: %s digest is only valid on a remote: source", label)
	}
	if !validSource(source) {
		return fmt.Errorf("parse config: %s source %q is invalid; use builtin:<name>, local:<name>, or remote:<url>", label, source)
	}
	return nil
}

// variantToken rejects an invalid OpenCode frontmatter variant: empty after
// trim, whitespace, or a non-token character.
