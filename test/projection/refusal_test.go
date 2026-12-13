package projection

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/Novirmor/homonto/internal/projection"
)

// stage is the kind of a refusal: the config does not load, the plan fails,
// or one harness is skipped (apply writes the others and exits non-zero).
type stage string

const (
	atBuild stage = "build"
	atPlan  stage = "plan"
	atSkip  stage = "skip"
)

// refusedAt runs the pipeline as apply does and reports the refusal, or "".
func refusedAt(config, home string) stage {
	p, err := projection.Build(context.Background(), config, home, "homonto")
	if err != nil {
		return atBuild
	}
	sets, err := p.Plan()
	if err != nil {
		return atPlan
	}
	if err := p.Apply(context.Background(), sets); err != nil {
		return atPlan
	}
	if len(p.Warnings) > 0 {
		return atSkip
	}
	return ""
}

const toModels = `
[subagents.homonto.opencode]
model = "a/b"
[subagents.to-explorer.opencode]
model = "a/b"
[subagents.to-implementer.opencode]
model = "a/b"
[subagents.to-reviewer.opencode]
model = "a/b"
[subagents.to-skeptic.opencode]
model = "a/b"
`

// TestRefusals: each config is refused with its kind. A config that does not
// load or plan writes nothing; a skipped harness leaves your files unchanged.
func TestRefusals(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", "")
	for name, c := range map[string]struct {
		config string
		files  []txtarFile
		want   stage
	}{
		"mcp table":               {config: "[mcps.x]\ncommand = \"x\"\n", want: atBuild},
		"workflow as an engine":   {config: "[engines.h]\nsource = \"builtin:h\"\nscope = \"project\"\n", want: atBuild},
		"unknown tooling":         {config: "[tooling]\ncode_intel = \"ctags\"\n", want: atBuild},
		"unknown tmp key":         {config: "[tmp]\npath = \".tmp\"\n", want: atBuild},
		"plugin config":           {config: "[plugins.opencode.x]\nsource = \"x\"\nconfig = { a = 1 }\n", want: atBuild},
		"removed bridge":          {config: "[integrations.opencode]\nworkflow_bridge = true\n", want: atBuild},
		"claude marketplace":      {config: "harnesses = [\"claude\"]\n[marketplaces.claude.x]\nsource = \"x\"\n", want: atBuild},
		"opencode agent no model": {config: "[engines.to]\nsource = \"builtin:to\"\nscope = \"project\"\n", want: atBuild},
		"existing Claude project agent": {
			config: "harnesses = [\"claude\"]\n[engines.to]\nsource = \"builtin:to\"\nscope = \"project\"\n",
			files:  []txtarFile{{name: "repo/.claude/settings.json", data: []byte(`{"agent":"mine"}`)}},
			want:   atSkip,
		},
		"existing Claude project status line": {
			config: "harnesses = [\"claude\"]\n[plugins.claude.hud]\n",
			files:  []txtarFile{{name: "repo/.claude/settings.json", data: []byte(`{"statusLine":{"type":"command","command":"mine"}}`)}},
			want:   atSkip,
		},
		"real file at a skill link": {
			config: "[skills.handoff]\nsource = \"builtin:handoff\"\nscope = \"project\"\n",
			files:  []txtarFile{{name: "repo/.opencode/skills/handoff", data: []byte("mine\n")}},
			want:   atSkip,
		},
		"real file at an agent link": {
			config: "[engines.to]\nsource = \"builtin:to\"\nscope = \"project\"\n" + toModels,
			files:  []txtarFile{{name: "repo/.opencode/agent/to-reviewer.md", data: []byte("my own reviewer\n")}},
			want:   atSkip,
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			root := t.TempDir()
			write(t, root, append(c.files, txtarFile{name: "repo/homonto.toml", data: []byte(c.config)}))
			if err := os.MkdirAll(filepath.Join(root, "home"), 0o755); err != nil {
				t.Fatal(err)
			}
			before := dump(t, root)
			got := refusedAt(filepath.Join(root, "repo", "homonto.toml"), filepath.Join(root, "home"))
			if got != c.want {
				t.Fatalf("refused as %q, want %q", got, c.want)
			}
			if got == atSkip {
				for _, f := range c.files {
					if data, err := os.ReadFile(filepath.Join(root, f.name)); err != nil || !bytes.Equal(data, f.data) {
						t.Fatalf("%s changed: %q, %v", f.name, data, err)
					}
				}
				return
			}
			if after := dump(t, root); !bytes.Equal(before, after) {
				t.Fatalf("a refused apply changed the tree:\n%s", firstDiff(before, after))
			}
		})
	}
}
