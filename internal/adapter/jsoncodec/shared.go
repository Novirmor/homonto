package jsoncodec

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/Novirmor/homonto/internal/jsonutil"
	"github.com/Novirmor/homonto/internal/secret"
	"github.com/Novirmor/homonto/internal/state"
)

// Shared merges settings with the user. Only entries actually appended
// on the last apply belong to us; a permission mentioning our tools may be
// the user's explicit denial of one of them (ADR 0102).
type Shared struct {
	Codec
	State              *state.State
	Tool, Prefix, File string
	MergeList          func(path string) bool
	ProtectScalars     bool
}

type entries []json.RawMessage

func (c Shared) list(raw, path string) (entries, error) {
	var items entries
	if json.Unmarshal([]byte(raw), &items) != nil || items == nil {
		return nil, fmt.Errorf("%s: expected a list at %s in %s", c.Tool, path, c.File)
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

func (c Shared) parts(doc []byte, path string) (entries, entries, error) {
	if parent, _, nested := strings.Cut(path, "."); nested {
		if raw, ok := jsonutil.GetJSON(doc, parent); ok && jsonutil.ObjectRoot([]byte(raw)) != nil {
			return nil, nil, fmt.Errorf("%s: expected an object at %s in %s", c.Tool, parent, c.File)
		}
	}
	raw, present := jsonutil.GetJSON(doc, path)
	if !present {
		return nil, nil, nil
	}
	items, err := c.list(raw, path)
	if err != nil {
		return nil, nil, err
	}
	previous, ok := c.State.Get(c.Tool, c.Prefix+path)
	if !ok {
		return nil, items, nil
	}
	recorded, err := c.list(previous.Desired, path)
	if err != nil {
		return nil, nil, err
	}
	mine, theirs := split(items, recorded)
	return mine, theirs, nil
}

func (c Shared) owns(path, value string) bool {
	e, ok := c.State.Get(c.Tool, c.Prefix+path)
	return ok && e.Applied == secret.Hash(value)
}

func (c Shared) conflict(path string) error {
	return fmt.Errorf("%s: refusing to replace your %s in %s; resolve the conflict before applying", c.Tool, path, c.File)
}

// ExcludeUserSettings avoids adopting a pre-existing identical entry:
// otherwise removing the runtime later would remove the user's copy too.
func (c Shared) ExcludeUserSettings(doc []byte, desired map[string]string) error {
	for key, want := range desired {
		path := strings.TrimPrefix(key, c.Prefix)
		if !c.MergeList(path) {
			if !c.ProtectScalars {
				continue
			}
			value, present, err := c.Get(doc, path)
			if err != nil {
				return err
			}
			if present && !c.owns(path, value) {
				if value != c.Canonical(want) {
					return c.conflict(path)
				}
				delete(desired, key)
			}
			continue
		}
		_, theirs, err := c.parts(doc, path)
		if err != nil {
			return err
		}
		items, err := c.list(want, path)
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

func (c Shared) Get(doc []byte, path string) (string, bool, error) {
	if !c.MergeList(path) {
		return c.Codec.Get(doc, path)
	}
	mine, _, err := c.parts(doc, path)
	if err != nil || len(mine) == 0 {
		return "", false, err
	}
	b, err := json.Marshal(mine)
	return c.Canonical(string(b)), true, err
}

func (c Shared) Set(doc []byte, path, value string) ([]byte, error) {
	if !c.MergeList(path) {
		if !c.ProtectScalars {
			return c.Codec.Set(doc, path, value)
		}
		old, present, err := c.Get(doc, path)
		if err != nil {
			return nil, err
		}
		if present && !c.owns(path, old) {
			return nil, c.conflict(path)
		}
		return c.Codec.Set(doc, path, value)
	}
	_, theirs, err := c.parts(doc, path)
	if err != nil {
		return nil, err
	}
	mine, err := c.list(value, path)
	if err != nil {
		return nil, err
	}
	if shared, _ := split(mine, theirs); len(shared) != 0 {
		return nil, c.conflict(path) // user added it between plan and apply
	}
	return jsonutil.SetJSON(doc, path, append(theirs, mine...))
}

func (c Shared) Delete(doc []byte, path string) ([]byte, error) {
	if !c.MergeList(path) {
		if !c.ProtectScalars {
			return c.Codec.Delete(doc, path)
		}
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
