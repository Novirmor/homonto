package claude

import (
	"encoding/json"
	"strings"

	"github.com/Novirmor/homonto/internal/adapter/jsoncodec"
	"github.com/Novirmor/homonto/internal/jsonutil"
)

// settingsCodec reads and writes the project's .claude/settings.json so that
// homonto's entries merge with the user's (ADR 0101). In a list homonto adds
// to — the permission lists, each hook event, enabledMcpjsonServers — the
// value at a path is only homonto's own entries: Get returns them, Set
// replaces them and keeps the user's, Delete removes them and drops the list
// only once it is empty. Every other path is owned whole, as before.
type settingsCodec struct{ jsoncodec.Codec }

// ownedBy reports, for a list path homonto merges into, whether an entry is
// homonto's; ok is false for a path homonto owns whole.
func ownedBy(path string) (owned func(entry any) bool, ok bool) {
	switch {
	case strings.HasPrefix(path, "hooks."):
		return isHomontoHookGroup, true
	case strings.HasPrefix(path, "permissions."):
		return func(entry any) bool {
			s, _ := entry.(string)
			return strings.HasPrefix(s, "mcp__"+RuntimeServer+"__") || strings.HasPrefix(s, "Bash(homonto runtime")
		}, true
	case path == "enabledMcpjsonServers":
		return func(entry any) bool { return entry == RuntimeServer }, true
	}
	return nil, false
}

// isHomontoHookGroup reports whether a hook group runs only homonto's runtime.
func isHomontoHookGroup(entry any) bool {
	group, _ := entry.(map[string]any)
	hooks, _ := group["hooks"].([]any)
	if len(hooks) == 0 {
		return false
	}
	for _, h := range hooks {
		hook, _ := h.(map[string]any)
		if command, _ := hook["command"].(string); !strings.HasPrefix(command, "homonto runtime ") {
			return false
		}
	}
	return true
}

// list reads the array at path, and whether something is there.
func list(doc []byte, path string) ([]any, bool) {
	raw, ok := jsonutil.GetJSON(doc, path)
	if !ok {
		return nil, false
	}
	var entries []any
	if json.Unmarshal([]byte(raw), &entries) != nil {
		return nil, true // not a list: Set replaces it, Get reports nothing of homonto's
	}
	return entries, true
}

func split(entries []any, owned func(any) bool) (mine, theirs []any) {
	for _, e := range entries {
		if owned(e) {
			mine = append(mine, e)
		} else {
			theirs = append(theirs, e)
		}
	}
	return mine, theirs
}

func (c settingsCodec) Get(doc []byte, path string) (string, bool, error) {
	owned, merged := ownedBy(path)
	if !merged {
		return c.Codec.Get(doc, path)
	}
	entries, _ := list(doc, path)
	mine, _ := split(entries, owned)
	if len(mine) == 0 {
		return "", false, nil
	}
	b, err := json.Marshal(mine)
	if err != nil {
		return "", false, err
	}
	return c.Canonical(string(b)), true, nil
}

func (c settingsCodec) Set(doc []byte, path, jsonValue string) ([]byte, error) {
	owned, merged := ownedBy(path)
	if !merged {
		return c.Codec.Set(doc, path, jsonValue)
	}
	var mine []any
	if err := json.Unmarshal([]byte(jsonValue), &mine); err != nil {
		return nil, err
	}
	entries, _ := list(doc, path)
	_, theirs := split(entries, owned)
	return jsonutil.SetJSON(doc, path, append(theirs, mine...))
}

func (c settingsCodec) Delete(doc []byte, path string) ([]byte, error) {
	owned, merged := ownedBy(path)
	if !merged {
		return c.Codec.Delete(doc, path)
	}
	entries, present := list(doc, path)
	if !present {
		return doc, nil
	}
	_, theirs := split(entries, owned)
	if len(theirs) == 0 {
		return jsonutil.DeleteJSON(doc, path)
	}
	return jsonutil.SetJSON(doc, path, theirs)
}
