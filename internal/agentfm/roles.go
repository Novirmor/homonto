package agentfm

import (
	"fmt"
	"io/fs"
	"sync"

	embedded "github.com/Novirmor/homonto/catalog"
)

// Role is a builtin workflow subagent's place in the division of labor, read
// from its own capability intent in the embedded catalog.
type Role struct {
	// Coordinator is the primary writable agent that owns workflow records.
	Coordinator bool
	// Writer edits sources but never the coordinator's records.
	Writer bool
}

var builtinRoles = sync.OnceValues(func() (map[string]Role, error) {
	entries, err := embedded.SubagentPaths()
	if err != nil {
		return nil, err
	}
	roles := map[string]Role{}
	for name, file := range entries {
		data, err := fs.ReadFile(embedded.FS, file)
		if err != nil {
			return nil, err
		}
		fm, _, ok := split(data)
		if !ok {
			return nil, fmt.Errorf("agentfm: builtin subagent %q has no frontmatter", name)
		}
		h, present, err := parseHomonto(fm)
		if err != nil || !present {
			return nil, fmt.Errorf("agentfm: builtin subagent %q needs a valid homonto block: %v", name, err)
		}
		roles[name] = Role{Coordinator: h.Primary && !h.ReadOnly, Writer: !h.Primary && !h.ReadOnly}
	}
	return roles, nil
})

// BuiltinRoles returns the embedded catalog's subagents by name. Only these
// receive workflow tool rules and workspace directory rules, so adding a
// bundled role needs no list edits, and other agents cannot claim either.
func BuiltinRoles() (map[string]Role, error) { return builtinRoles() }
