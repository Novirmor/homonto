package opencode

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/Novirmor/homonto/internal/adapter"
	"github.com/Novirmor/homonto/internal/adapter/baseadapter"
	"github.com/Novirmor/homonto/internal/adapter/fileproj"
	"github.com/Novirmor/homonto/internal/jsonutil"
	"github.com/Novirmor/homonto/internal/state"
	"github.com/tidwall/gjson"
)

func arrayHas(doc []byte, path, elem string) bool {
	for _, v := range gjson.GetBytes(doc, path).Array() {
		if v.Type == gjson.String && v.Str == elem {
			return true
		}
	}
	return false
}

// OpenCode gives the native array precedence, even when it is empty.
func pluginKey(doc []byte) string {
	if !gjson.GetBytes(doc, "plugins").Exists() && gjson.GetBytes(doc, "plugin").Exists() {
		return "plugin"
	}
	return "plugins"
}

func recordedPlugin(key, desired string) string {
	if v := gjson.Parse(desired); v.Type == gjson.String {
		return v.Str
	}
	return trim(key, "plugin.")
}

func checkPluginArray(doc []byte, entry string) error {
	key := pluginKey(doc)
	list := gjson.GetBytes(doc, key)
	if list.Exists() && !list.IsArray() {
		return fmt.Errorf("opencode: %s is not an array", key)
	}
	for i, v := range list.Array() {
		if key == "plugin" && v.Type != gjson.String {
			return fmt.Errorf("opencode: migrate plugin[%d] to the native plugins array before applying; only string entries can be moved automatically", i)
		}
		if v.IsObject() && v.Get("package").String() == entry {
			return fmt.Errorf("opencode: plugins[%d] already configures %q; remove the duplicate homonto declaration or manage it as a string", i, entry)
		}
	}
	return nil
}

// Move the entire checked string list so adding a managed plugin never
// shadows user entries. Never merge a shadowed list into an existing one.
func promotePlugins(doc []byte) ([]byte, error) {
	doc, err := jsonutil.SetJSON(doc, "plugins", gjson.GetBytes(doc, "plugin").Value())
	if err != nil {
		return nil, err
	}
	return jsonutil.DeleteJSON(doc, "plugin")
}

func hasPrefix(s, p string) bool { return strings.HasPrefix(s, p) }
func trim(s, p string) string    { return strings.TrimPrefix(s, p) }

// managedPrefix reports whether a state key is pruned by the generic delete
// loop: plugin.* (bespoke array membership) and the file-projection prefixes.
// The structured-document prefixes (mcp./setting./tui.) are pruned by their
// structproj.Project calls instead, so they are excluded here to avoid a double
// delete.
// ownSkillLink reports whether a recorded skill or command link points into
// the user's own content directory: a local: declaration from before skills
// and commands became bring-your-own (ADR 0085). Package and builtin links
// point into the materialized catalog instead.
func (a *Adapter) ownSkillLink(st *state.State, key string) bool {
	var dir string
	switch {
	case hasPrefix(key, "skill."):
		dir = filepath.Join(a.Content, "skills")
	case hasPrefix(key, "command."):
		dir = filepath.Join(a.Content, "commands")
	default:
		return false
	}
	e, ok := st.Get("opencode", key)
	if !ok || a.Content == "" {
		return false
	}
	src, ok := fileproj.RecordedSrc(e.Desired)
	if !ok {
		return false
	}
	if strings.HasPrefix(src, filepath.Clean(dir)+string(filepath.Separator)) {
		return true
	}
	// A recorded absolute source still names the old root after a move.
	// Recognize its project-relative content directory, not the current root.
	// This only releases state; it never rewrites or removes the user's link.
	if a.ProjectRoot == "" {
		return false
	}
	rel, err := filepath.Rel(a.ProjectRoot, dir)
	if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return false
	}
	return strings.HasSuffix(filepath.Dir(src), string(filepath.Separator)+rel)
}

func managedPrefix(k string) bool {
	return baseadapter.HasAnyPrefix(k, "plugin.", "skill.", "command.", "subagent.")
}

// filterChanges returns the subset of changes whose keys are in prefix, so each
// structproj namespace applies only the changes it owns.
func filterChanges(changes []adapter.Change, prefix string) []adapter.Change {
	return baseadapter.FilterChanges(changes, prefix)
}

// readStandardized reads a managed tool document normalized for the codec
// (missing file = empty object; unparseable = error; non-object root named).
func readStandardized(path string) ([]byte, error) {
	return baseadapter.ReadStandardizedJSON(path)
}
