package claude

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/Novirmor/homonto/internal/adapter/jsoncodec"
	"github.com/Novirmor/homonto/internal/jsonutil"
	"github.com/Novirmor/homonto/internal/secret"
	"github.com/Novirmor/homonto/internal/state"
)

// Project settings are shared with the user. Only entries actually appended
// on the last apply belong to us; a permission mentioning our tools may be
// the user's explicit denial of one of them (ADR 0102).
type settingsCodec struct {
	jsoncodec.Codec
	st *state.State
}

func mergedList(path string) bool {
	return strings.HasPrefix(path, "hooks.") || strings.HasPrefix(path, "permissions.") || path == "enabledMcpjsonServers"
}

type entries []json.RawMessage

func list(raw, path string) (entries, error) {
	var items entries
	if json.Unmarshal([]byte(raw), &items) != nil || items == nil {
		return nil, fmt.Errorf("claude: expected a list at %s in .claude/settings.json", path)
	}
	return items, nil
}

// Split off at most one copy per recorded item, from the end where we
// append. Keep the order and multiplicity of the remaining entries.
func split(items, recorded entries) (mine, theirs entries) {
	counts := make(map[string]int)
	for _, v := range recorded {
		counts[jsonutil.Canonical(string(v))]++
	}
	for _, v := range slices.Backward(items) {
		key := jsonutil.Canonical(string(v))
		if counts[key] > 0 {
			counts[key]--
			mine = append(mine, v)
		} else {
			theirs = append(theirs, v)
		}
	}
	slices.Reverse(mine)
	slices.Reverse(theirs)
	return mine, theirs
}

func (c settingsCodec) parts(doc []byte, path string) (entries, entries, error) {
	if parent, _, nested := strings.Cut(path, "."); nested {
		if raw, ok := jsonutil.GetJSON(doc, parent); ok && jsonutil.ObjectRoot([]byte(raw)) != nil {
			return nil, nil, fmt.Errorf("claude: expected an object at %s in .claude/settings.json", parent)
		}
	}
	raw, present := jsonutil.GetJSON(doc, path)
	if !present {
		return nil, nil, nil
	}
	items, err := list(raw, path)
	if err != nil {
		return nil, nil, err
	}
	previous, ok := c.st.Get(Tool, "projsetting."+path)
	if !ok {
		return nil, items, nil
	}
	recorded, err := list(previous.Desired, path)
	if err != nil {
		return nil, nil, err
	}
	mine, theirs := split(items, recorded)
	return mine, theirs, nil
}

func (c settingsCodec) owns(path, value string) bool {
	e, ok := c.st.Get(Tool, "projsetting."+path)
	return ok && e.Applied == secret.Hash(value)
}

func conflict(path string) error {
	return fmt.Errorf("claude: refusing to replace your %s in .claude/settings.json; resolve the conflict before applying", path)
}

// Do not adopt a pre-existing entry even when it happens to be identical:
// otherwise removing the runtime later would remove the user's copy too.
func (c settingsCodec) excludeUserSettings(doc []byte, desired map[string]string) error {
	for key, want := range desired {
		path := projSettingDocPath(key)
		if !mergedList(path) {
			value, present, err := c.Get(doc, path)
			if err != nil {
				return err
			}
			if present && !c.owns(path, value) {
				if value != c.Canonical(want) {
					return conflict(path)
				}
				delete(desired, key)
			}
			continue
		}
		_, theirs, err := c.parts(doc, path)
		if err != nil {
			return err
		}
		items, err := list(want, path)
		if err != nil {
			return err
		}
		shared, needed := split(items, theirs)
		switch {
		case len(needed) == 0:
			delete(desired, key)
		case len(shared) > 0:
			b, err := json.Marshal(needed)
			if err != nil {
				return err
			}
			desired[key] = string(b)
		}
	}
	return nil
}

func (c settingsCodec) Get(doc []byte, path string) (string, bool, error) {
	if !mergedList(path) {
		return c.Codec.Get(doc, path)
	}
	mine, _, err := c.parts(doc, path)
	if err != nil || len(mine) == 0 {
		return "", false, err
	}
	b, err := json.Marshal(mine)
	return c.Canonical(string(b)), true, err
}

func (c settingsCodec) Set(doc []byte, path, value string) ([]byte, error) {
	if !mergedList(path) {
		old, present, err := c.Get(doc, path)
		if err != nil {
			return nil, err
		}
		if present && !c.owns(path, old) {
			return nil, conflict(path)
		}
		return c.Codec.Set(doc, path, value)
	}
	_, theirs, err := c.parts(doc, path)
	if err != nil {
		return nil, err
	}
	mine, err := list(value, path)
	if err != nil {
		return nil, err
	}
	if shared, _ := split(mine, theirs); len(shared) != 0 {
		return nil, conflict(path) // user added it between plan and apply
	}
	return jsonutil.SetJSON(doc, path, append(theirs, mine...))
}

func (c settingsCodec) Delete(doc []byte, path string) ([]byte, error) {
	if !mergedList(path) {
		old, present, err := c.Get(doc, path)
		if err != nil || !present || !c.owns(path, old) {
			return doc, err
		}
		return c.Codec.Delete(doc, path)
	}
	mine, theirs, err := c.parts(doc, path)
	if err != nil || len(mine) == 0 {
		return doc, err
	}
	if len(theirs) == 0 {
		return jsonutil.DeleteJSON(doc, path)
	}
	return jsonutil.SetJSON(doc, path, theirs)
}
