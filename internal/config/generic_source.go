package config

import (
	"embed"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/Novirmor/homonto/internal/remote"
	"github.com/Novirmor/homonto/internal/tomlutil"
	toml "github.com/pelletier/go-toml/v2"
)

//go:embed presets/*.toml
var presetFiles embed.FS

var genericPresets = loadBuiltinPresets()

func loadBuiltinPresets() map[string]GenericLayout {
	files, err := presetFiles.ReadDir("presets")
	if err != nil {
		panic(err)
	}
	out := make(map[string]GenericLayout, len(files))
	for _, file := range files {
		data, err := presetFiles.ReadFile("presets/" + file.Name())
		if err != nil {
			panic(err)
		}
		layout, err := parseGenericPreset(data)
		if err != nil {
			panic(fmt.Errorf("embedded preset %s: %w", file.Name(), err))
		}
		out[strings.TrimSuffix(file.Name(), ".toml")] = layout
	}
	return out
}

// All three sources use the same flat, data-only document. A preset cannot
// select another source, supply a pin or change the project's harness list.
func parseGenericPreset(data []byte) (GenericLayout, error) {
	var fields map[string]any
	if err := toml.Unmarshal(tomlutil.StripBOM(data), &fields); err != nil {
		return GenericLayout{}, err
	}
	if len(fields) == 0 {
		return GenericLayout{}, fmt.Errorf("empty generic preset")
	}
	if err := validateGenericFields(fields, false); err != nil {
		return GenericLayout{}, err
	}
	layout := genericDefaultLayout.withOverrides(fields)
	return layout, layout.validatePaths()
}

// GenericPresetSource normalizes the original preset shorthand.
func (c *Config) GenericPresetSource() Resource {
	get := func(key string) string {
		s, _ := c.Settings.Generic[key].(string)
		return strings.TrimSpace(s)
	}
	source := get("source")
	if name := get("preset"); name != "" {
		source = "builtin:" + name
	}
	return Resource{Source: source, Digest: get("digest")}
}

func validateGenericSettings(c *Config) error {
	fields := c.Settings.Generic
	if err := validateGenericFields(fields, true); err != nil {
		return err
	}
	if fields["preset"] != nil && fields["source"] != nil {
		return fmt.Errorf("parse config: settings.generic: choose either preset or source")
	}
	r := c.GenericPresetSource()
	if r.Source == "" && fields["source"] == nil && fields["digest"] == nil {
		return c.GenericLayout().validatePaths()
	}
	if err := validateSource("settings.generic", r.Source, r.Digest, true); err != nil {
		return err
	}
	if remote.IsRemoteSource(r.Source) {
		// Projector.Build supplies the verified directory before planning.
		return nil
	}
	if name, ok := strings.CutPrefix(r.Source, "builtin:"); ok {
		if _, ok := genericPresets[name]; !ok {
			return fmt.Errorf("parse config: settings.generic.preset %q is unknown (accepted: %s)", name, strings.Join(sortedKeys(genericPresets), ", "))
		}
		return c.GenericLayout().validatePaths()
	}
	path := strings.TrimPrefix(r.Source, "local:")
	if err := validateGenericRelPath("settings.generic.source", path); err != nil {
		return err
	}
	return c.loadGenericPreset(c.baseDir, path)
}

// SetRemoteGenericPreset loads only the manifest from an already verified tree.
func (c *Config) SetRemoteGenericPreset(dir string) error {
	return c.loadGenericPreset(dir, "preset.toml")
}

func (c *Config) loadGenericPreset(dir, path string) error {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer root.Close()
	info, err := root.Stat(path)
	if err == nil && info.IsDir() {
		path = filepath.Join(path, "preset.toml")
		info, err = root.Stat(path)
	}
	if err != nil {
		return fmt.Errorf("generic preset: %w", err)
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("generic preset %q must be a regular file", path)
	}
	data, err := root.ReadFile(path)
	if err != nil {
		return fmt.Errorf("generic preset: %w", err)
	}
	layout, err := parseGenericPreset(data)
	if err != nil {
		return fmt.Errorf("generic preset %q: %w", path, err)
	}
	if err := layout.withOverrides(c.Settings.Generic).validatePaths(); err != nil {
		return err
	}
	c.genericProfile = &layout
	return nil
}
