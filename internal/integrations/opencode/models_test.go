package opencode

import (
	"testing"

	"github.com/Novirmor/homonto/internal/config"
)

// Without [settings.opencode], leave the session and title models to OpenCode.
func TestDesiredSettings_NoMainModelWhenSettingsAbsent(t *testing.T) {
	c := &config.Config{
		Packages: map[string]config.Resource{
			"onto": {Source: "builtin:onto", Scope: "project", Targets: []string{"opencode"}},
		},
	}
	a := New(t.TempDir(), t.TempDir())
	if got := a.desiredSettings(c); len(got) != 0 {
		t.Errorf("unexpected settings without [settings.opencode]: %v", got)
	}
}

// An explicit [settings.opencode].model is the only way to project
// setting.model. It lands in the global opencode.jsonc.
func TestDesiredSettings_ExplicitSettingStillProjects(t *testing.T) {
	c := &config.Config{
		Packages: map[string]config.Resource{
			"onto": {Source: "builtin:onto", Scope: "project", Targets: []string{"opencode"}},
		},
		Settings: config.Settings{OpenCode: map[string]any{"model": "explicit/model"}},
	}
	a := New(t.TempDir(), t.TempDir())
	if got := a.desiredSettings(c); got["setting.model"] != `"explicit/model"` {
		t.Errorf("explicit [settings.opencode].model must project, got %q", got["setting.model"])
	}
}

// projectScopedConfig is a config whose only model-backed resource is a
// project-scoped framework. homonto no longer derives any route-driven keys,
// so desiredProjectSettings is empty regardless of scope.
func projectScopedConfig() *config.Config {
	return &config.Config{
		Packages: map[string]config.Resource{
			"onto": {Source: "builtin:onto", Scope: "project", Targets: []string{"opencode"}},
		},
	}
}

func TestDesiredSettings_ProjectScopedNoSynthesizedModelKeys(t *testing.T) {
	c := projectScopedConfig()
	a := New(t.TempDir(), t.TempDir()).WithProjectRoot(t.TempDir())
	if got := a.desiredSettings(c); len(got) != 0 {
		t.Errorf("project-scoped resources must not synthesize global settings: %v", got)
	}
	proj := a.desiredProjectSettings(c)
	if len(proj) != 0 {
		t.Errorf("no route-derived project settings exist anymore, got %v", proj)
	}
}

func TestDesiredSettings_UserScopedNoSynthesizedModelKeys(t *testing.T) {
	c := projectScopedConfig()
	c.Packages["onto"] = config.Resource{Source: "builtin:onto", Scope: "user", Targets: []string{"opencode"}}
	a := New(t.TempDir(), t.TempDir()).WithProjectRoot(t.TempDir())
	if got := a.desiredSettings(c); len(got) != 0 {
		t.Errorf("a user-scoped framework must not synthesize model keys, got %v", got)
	}
	if proj := a.desiredProjectSettings(c); len(proj) != 0 {
		t.Errorf("no route-derived project settings exist anymore, got %v", proj)
	}
}
