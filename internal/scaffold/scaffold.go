package scaffold

import (
	"os"
	"path/filepath"
	"strings"
)

var files = map[string]string{
	"homonto.toml": `# homonto — declarative config for AI coding tools.
# Secrets are referenced, never stored: use ${pass:path} or ${ENV_VAR}.
# MCP servers and your own skills are bring-your-own: configure them in
# the harness directly; homonto does not manage them.

# Harnesses: declarations without their own targets go to OpenCode unless
# this lists others. See docs/guides/claude-code.md and docs/guides/antigravity.md.
# harnesses = ["opencode", "claude", "antigravity"]

# [engines.onto]
# source = "builtin:onto"
# scope = "project"
# Set a model for each OpenCode agent in this package.
# [subagents.homonto.opencode]
# model = "anthropic/claude-opus-4-8"
# [subagents.onto-explorer.opencode]
# model = "openai/gpt-5-mini"
# [subagents.onto-reviewer.opencode]
# model = "anthropic/claude-opus-4-8"
# [subagents.onto-implementer.opencode]
# model = "anthropic/claude-sonnet-4-5"
# [subagents.onto-skeptic.opencode]
# model = "anthropic/claude-opus-4-8"

# [skills.handoff]
# source = "builtin:handoff"
# scope = "project"

# [commands.grill]
# source = "builtin:grill"
# scope = "user"
# targets = ["opencode"]

# A standalone OpenCode builtin needs its model block too. Use a source not
# already installed by a package (the onto engine above owns onto-reviewer).
# [subagents.reviewer]
# source = "builtin:to-reviewer"
# scope = "project"
# [subagents.reviewer.opencode]
# model = "anthropic/claude-opus-4-8"

# [plugins.opencode.opencode-quota]
# source = "@slkiser/opencode-quota"   # npm package

# A declared scratch directory every writable agent can use without prompts
# (apply creates it, keeps it gitignored, and generates the skill reference
# that names it). homonto never deletes its content.
# [tmp]
# dir = ".tmp"

# Claude Code agents inherit the session model; pin one per agent if needed.
# [subagents.onto-reviewer.claude]
# model = "opus"
# effort = "high"
# [settings.claude]
# model = "sonnet"
# Claude Code plugins:
# [plugins.claude.homonto]         # workflow runtime (on with onto, to or h)
# config = { status_line = true, permission_suggestions = true }
# [plugins.claude.hud]             # heads-up display (placeholder)

# Antigravity: keep "antigravity" in harnesses above and enable an engine.
# The skeptic inherits the reviewer's model and effort.
# [subagents.engine.implementer.antigravity]
# model  = "Gemini Neon"
# effort = "high"

# [subagents.engine.reviewer.antigravity]
# model  = "Gemini Carbon"
# effort = "medium"

# [subagents.engine.explorer.antigravity]
# model  = "Gemini Hydrogen"
# effort = "low"

# The main session model is operator-controlled. homonto projects it ONLY when
# you declare it explicitly here; otherwise the tool uses its own default.
# [settings.opencode]
# model = "anthropic/claude-opus-4-8"
`,
	".gitignore":   "/.homonto/\n.env\n",
	".env.example": "# Document non-pass secrets here, then copy to .env (gitignored).\n# BRAVE_API_KEY=\n",
}

// Init scaffolds a homonto repo. It creates missing files, and — for an
// existing .gitignore — augments it with any missing homonto entries (so a repo
// that already has a .gitignore still ignores /.homonto/ and .env) rather than
// silently skipping it. It returns the files it created and the ones it updated.
func Init(dir string) (created, updated []string, err error) {
	for name, body := range files {
		p := filepath.Join(dir, name)
		if _, statErr := os.Stat(p); statErr == nil {
			if name == ".gitignore" {
				augmented, augErr := AugmentGitignore(p, body)
				if augErr != nil {
					return created, updated, augErr
				}
				if augmented {
					updated = append(updated, p)
				}
			}
			continue
		}
		if writeErr := os.WriteFile(p, []byte(body), 0o644); writeErr != nil {
			return created, updated, writeErr
		}
		created = append(created, p)
	}
	return created, updated, nil
}

// AugmentGitignore appends to path any newline-separated entry in want that is
// not already present, preserving existing content. It reports whether it
// wrote. Exported for the engine's [tmp] surface: apply keeps a declared
// scratch directory ignored with the same augment-only rule init uses.
func AugmentGitignore(path, want string) (bool, error) {
	existing, err := os.ReadFile(path)
	if err != nil {
		return false, err
	}
	have := map[string]bool{}
	for _, l := range strings.Split(string(existing), "\n") {
		have[strings.TrimSpace(l)] = true
	}
	var missing []string
	for _, l := range strings.Split(want, "\n") {
		if t := strings.TrimSpace(l); t != "" && !have[t] {
			missing = append(missing, t)
		}
	}
	if len(missing) == 0 {
		return false, nil
	}
	out := string(existing)
	if out != "" && !strings.HasSuffix(out, "\n") {
		out += "\n"
	}
	out += strings.Join(missing, "\n") + "\n"
	return true, os.WriteFile(path, []byte(out), 0o644)
}
