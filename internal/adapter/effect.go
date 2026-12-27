package adapter

import "strings"

// Effect describes how to checkpoint a change, independently of its display kind.
type Effect uint8

const (
	UnknownEffect Effect = iota
	LinkEffect
	AgentLinkEffect
	CopyEffect
	FileEffect
	SharedEntryEffect
	StructuredEffect
	RemoteEffect
)

type EffectDescriber interface{ SnapshotEffect(key string) Effect }

// CommonEffect describes the namespaces owned by the shared projectors.
func CommonEffect(key string) Effect {
	kind, name, ok := strings.Cut(key, ".")
	if !ok || name == "" {
		return UnknownEffect
	}
	switch kind {
	case "skill", "command":
		return LinkEffect
	case "subagent":
		return AgentLinkEffect
	case "subagentcopy":
		return CopyEffect
	case "remote":
		return RemoteEffect
	case "mcp", "projmcp", "setting", "projsetting", "tui", "plugin":
		return StructuredEffect
	default:
		return UnknownEffect
	}
}
