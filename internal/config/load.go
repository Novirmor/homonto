package config

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/Novirmor/homonto/internal/schema"
	"github.com/Novirmor/homonto/internal/tomlutil"
	"github.com/Novirmor/homonto/internal/workflowroot"
	"github.com/Novirmor/homonto/internal/workspace"
	toml "github.com/pelletier/go-toml/v2"
)

// decode parses the raw TOML and enforces the schema-version forward-safety
// guard. It is the first config-loading phase.
func decode(data []byte) (*Config, error) {
	data = tomlutil.StripBOM(data)
	var c Config
	if err := toml.Unmarshal(data, &c); err != nil {
		return nil, fmt.Errorf("parse config: %w", err)
	}
	// Forward-safety: refuse a config from a newer schema before any adapter,
	// plan, or apply logic runs, so an older binary never silently mis-applies
	// fields it does not understand (TOML unmarshal drops unknown keys). Absent/0
	// is a legacy config and retains implicit-repository semantics.
	if c.SchemaVersion > CurrentConfigSchemaVersion {
		return nil, fmt.Errorf("parse config: unknown config schema version %d (this binary supports up to %d) — upgrade homonto: %w", c.SchemaVersion, CurrentConfigSchemaVersion, schema.ErrTooNew)
	}
	if c.SchemaVersion < 0 {
		return nil, fmt.Errorf("parse config: schema_version must be non-negative")
	}
	if err := toml.NewDecoder(bytes.NewReader(data)).DisallowUnknownFields().Decode(&c); err != nil {
		var missing *toml.StrictMissingError
		if errors.As(err, &missing) {
			return nil, fmt.Errorf("parse config: unknown configuration fields:\n%s: %w", missing.String(), err)
		}
		return nil, fmt.Errorf("parse config: %w", err)
	}
	for name, s := range c.Subagents {
		hasRoles := s.Explorer != nil || s.Implementer != nil || s.Reviewer != nil || s.Skeptic != nil || s.No != nil || s.To != nil || s.Onto != nil
		if !hasRoles {
			continue
		}
		if name != "engine" || s.Source != "" || s.Scope != "" || s.Repo != "" || s.Mode != "" || s.Version != "" || s.Digest != "" || len(s.Targets) != 0 || s.IsTuneOnly() {
			return nil, fmt.Errorf("parse config: nested engine roles are only allowed under [subagents.engine] without an agent declaration")
		}
		c.EngineRoleDefaults = EngineRoles{Explorer: s.Explorer, Implementer: s.Implementer, Reviewer: s.Reviewer, Skeptic: s.Skeptic}
		c.EngineRoleOverrides = map[string]EngineRoles{}
		for engine, roles := range map[string]*EngineRoles{"no": s.No, "to": s.To, "onto": s.Onto} {
			if roles != nil {
				c.EngineRoleOverrides[engine] = *roles
			}
		}
		delete(c.Subagents, name)
	}
	for engine, roles := range c.EngineRoleOverrides {
		if err := validateEngineRoles("subagents.engine."+engine, roles); err != nil {
			return nil, err
		}
	}
	if err := validateEngineRoles("subagents.engine", c.EngineRoleDefaults); err != nil {
		return nil, err
	}
	// Validate before normalization can trim a model's control characters away.
	for _, name := range sortedKeys(c.Subagents) {
		for _, tool := range harnessIDs {
			if err := validateModelSpec(tool, "subagents."+name+"."+tool, c.Subagents[name].ModelOverrideFor(tool), false); err != nil {
				return nil, err
			}
		}
	}
	if c.SchemaVersion < 2 {
		var fields struct {
			Workflow struct {
				Git *string `toml:"git"`
			} `toml:"workflow"`
			Worktrees *struct {
				Dir string `toml:"dir"`
			} `toml:"worktrees"`
		}
		if err := toml.Unmarshal(data, &fields); err != nil {
			return nil, fmt.Errorf("parse config: %w", err)
		}
		if fields.Workflow.Git != nil || fields.Worktrees != nil {
			return nil, fmt.Errorf("parse config: workflow.git and [worktrees] require schema_version = 2; upgrade schema_version=2 explicitly")
		}
	}
	return &c, nil
}

func validateEngineRoles(label string, roles EngineRoles) error {
	for _, name := range []string{"explorer", "implementer", "reviewer", "skeptic"} {
		r := roles.role(name)
		if r == nil {
			continue
		}
		for tool, model := range map[string]EngineModelRoute{HarnessOpenCode: r.OpenCode, HarnessClaude: r.Claude, HarnessAntigravity: r.Antigravity, HarnessGeneric: r.Generic} {
			if err := validateModelSpec(tool, label+"."+name+"."+tool, ModelRoute{Model: model.Model, Variant: model.Variant, Effort: model.Effort}, false); err != nil {
				return err
			}
		}
	}
	return nil
}

// migrate folds legacy declaration forms into their current equivalents.
func migrate(c *Config) {
	// Option C: the imperative [agents.<name>] model is superseded by the
	// declarative [subagents.<name>] one. Fold every declared agent into an
	// equivalent copy-mode subagent (a declared [agents.X] wins over an explicit
	// [subagents.X] of the same name) and drop the agents table, so [agents.X]
	// still parses but is now projected by `apply` like any other subagent.
	if len(c.Agents) > 0 {
		if c.Subagents == nil {
			c.Subagents = map[string]Subagent{}
		}
		for name, ag := range c.Agents {
			mode := ag.Mode
			if mode == "" && strings.HasPrefix(ag.Source, "builtin:") {
				mode = "copy" // builtin agents had no linkable path — copy-only
			}
			// [agents.X] wins the DECLARATION, but a same-named [subagents.X]'s
			// per-tool model blocks are tuning, which [agents.X] has no syntax
			// for — carry them over instead of silently deleting them.
			prev := c.Subagents[name]
			c.Subagents[name] = Subagent{
				Source:      ag.Source,
				Scope:       "user", // agents installed at user scope
				Mode:        mode,
				Version:     ag.Version,
				Targets:     ag.Targets,
				Claude:      prev.Claude,
				OpenCode:    prev.OpenCode,
				Antigravity: prev.Antigravity,
				Generic:     prev.Generic,
			}
		}
		c.Agents = nil
	}
}

// normalize applies defaulting so downstream projection sees concrete values.
func normalize(c *Config) {
	// The old [frameworks.*] table is deliberately not decoded. Keep a single
	// effective package set for projection internals while public configuration
	// distinguishes workflows, engines and experts.
	defaultOwnPluginSources(c.Plugins.OpenCode)
	defaultOwnPluginSources(c.Plugins.Claude)
	defaultOwnPluginSources(c.Plugins.Antigravity)
	defaultOwnPluginSources(c.Plugins.Generic)
	// Subagents default to project scope when omitted (skills and commands still
	// require an explicit scope). Normalize before validation so downstream
	// projection sees a concrete scope. Model-route values are whitespace-trimmed
	// here too: validation used to trim while the render did not, so
	// `model = "opus "` passed the alias check and then missed the alias map at
	// render, silently dropping its variant.
	trimRoute := func(r ModelRoute) ModelRoute {
		return ModelRoute{
			Model:        strings.TrimSpace(r.Model),
			Effort:       strings.TrimSpace(r.Effort),
			Variant:      strings.TrimSpace(r.Variant),
			Steps:        r.Steps,
			BashAllowAdd: append([]string(nil), r.BashAllowAdd...),
		}
	}
	for name, r := range c.Subagents {
		if r.Scope == "" && !r.IsTuneOnly() {
			r.Scope = "project"
		}
		r.Claude = trimRoute(r.Claude)
		r.OpenCode = trimRoute(r.OpenCode)
		r.Antigravity = trimRoute(r.Antigravity)
		r.Generic = trimRoute(r.Generic)
		c.Subagents[name] = r
	}
	applyDefaultHarnesses(c)
	c.Packages = c.ExpertPackages()
	for name, r := range c.Workflows {
		c.Packages[name] = r
	}
	for name, r := range c.Engines {
		c.Packages[name] = r
	}
}

func Load(path string) (c *Config, err error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, fmt.Errorf("resolve config path %q: %w", path, err)
	}
	defer func() {
		if err != nil {
			err = fmt.Errorf("config %q: %w", abs, err)
		}
	}()
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read config: %w", err)
	}
	c, err = decode(data)
	if err != nil {
		return nil, err
	}
	migrate(c)
	normalize(c)
	c.baseDir = filepath.Dir(abs)
	if err := validate(c); err != nil {
		return nil, err
	}
	if c.SchemaVersion >= 2 {
		layout, err := workspace.Load(abs)
		if err != nil {
			return nil, err
		}
		c.repoDirs = layout.Repos
		c.Workflow.Git = layout.GitMode
		return c, nil
	}
	if err := resolveRepos(c); err != nil {
		return nil, err
	}
	if err := validateWorkflowRootLocation(c); err != nil {
		return nil, err
	}
	if err := validateWorkflowStateRoot(c, abs); err != nil {
		return nil, err
	}
	return c, nil
}

// validateWorkflowRootLocation rejects an existing configured root component
// that resolves outside the repository before projection can create workflow
// state through it.
func validateWorkflowRootLocation(c *Config) error {
	configRoot, err := filepath.EvalSymlinks(c.baseDir)
	if err != nil {
		return fmt.Errorf("parse config: resolving configuration repository: %w", err)
	}
	current := c.baseDir
	for _, component := range strings.Split(filepath.ToSlash(c.Workflow.RootOrDefault()), "/") {
		if component == "" || component == "." {
			continue
		}
		current = filepath.Join(current, component)
		info, err := os.Lstat(current)
		if os.IsNotExist(err) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("parse config: inspecting workflow.root %s: %w", current, err)
		}
		if info.Mode()&os.ModeSymlink == 0 {
			continue
		}
		resolved, err := filepath.EvalSymlinks(current)
		if err != nil {
			return fmt.Errorf("parse config: resolving workflow.root symlink %s: %w", current, err)
		}
		inside, err := filepath.Rel(configRoot, resolved)
		if err != nil || inside == ".." || strings.HasPrefix(inside, ".."+string(filepath.Separator)) {
			return fmt.Errorf("parse config: workflow.root resolves outside the configuration repository through symlink %s", current)
		}
	}
	return nil
}

// validateWorkflowStateRoot prevents a config edit from silently splitting
// durable workflow records between two trees. The marker is written by the
// workflow CLIs when they first create state; pre-marker docs layouts are also
// recognized so existing repositories get the same fail-closed protection.
func validateWorkflowStateRoot(c *Config, configPath string) error {
	if err := workflowroot.ValidateLayout(configPath, c.Workflow.RootOrDefault(), "existing", c.SchemaVersion); err != nil {
		return fmt.Errorf("parse config: %w", err)
	}
	return nil
}

// resolveRepos turns each [repos] path into the filesystem fact the later
// cross-repo stages will build on, failing closed at load (ADR 0024): the
// directory must exist, it must be a git worktree (a `.git` entry — a
// directory for a normal clone, a file for a linked worktree), two names
// must not resolve to one repository, and the config repo itself is never
// listed — it is implicit and already holds the designated state.
func resolveRepos(c *Config) error {
	if len(c.Repos) == 0 {
		return nil
	}
	names := make([]string, 0, len(c.Repos))
	for name := range c.Repos {
		names = append(names, name)
	}
	sort.Strings(names)
	resolved := make(map[string]string, len(names))
	byDir := map[string]string{} // abs dir -> first name
	for _, name := range names {
		p := c.Repos[name]
		// Absolute paths are honored as-is; relative paths resolve against
		// the config file's directory — the same anchoring local: framework
		// roots use.
		dir := p
		if !filepath.IsAbs(dir) {
			dir = filepath.Join(c.baseDir, dir)
		}
		dir = filepath.Clean(dir)
		if strings.ContainsAny(dir, "*?") {
			return fmt.Errorf("parse config: repos.%s: %s contains OpenCode permission wildcard characters", name, dir)
		}
		if info, err := os.Stat(dir); err != nil {
			return fmt.Errorf("parse config: repos.%s: %s does not exist (paths resolve relative to the config file)", name, dir)
		} else if !info.IsDir() {
			return fmt.Errorf("parse config: repos.%s: %s is not a directory", name, dir)
		}
		if _, err := os.Stat(filepath.Join(dir, ".git")); err != nil {
			return fmt.Errorf("parse config: repos.%s: %s is not a git worktree (no .git)", name, dir)
		}
		if prev, dup := byDir[dir]; dup {
			return fmt.Errorf("parse config: repos.%s and repos.%s resolve to the same repository (%s)", name, prev, dir)
		}
		byDir[dir] = name
		resolved[name] = dir
	}
	if prev, isSelf := byDir[c.baseDir]; isSelf {
		return fmt.Errorf("parse config: repos.%s resolves to the config repository itself; the config repo is implicit — declare only the OTHER repositories", prev)
	}
	c.repoDirs = resolved
	return nil
}
