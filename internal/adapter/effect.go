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
	return commonEffects[kind]
}

var commonEffects = map[string]Effect{
	"skill": LinkEffect, "command": LinkEffect, "subagent": AgentLinkEffect, "subagentcopy": CopyEffect,
	"remote": RemoteEffect, "mcp": StructuredEffect, "projmcp": StructuredEffect, "setting": StructuredEffect,
	"projsetting": StructuredEffect, "tui": StructuredEffect, "plugin": StructuredEffect,
}

// The generated kinds have adapter-specific checkpoint strategies.
const (
	GeneratedFileKind = "genfile"
	ProjectPluginKind = "projplugin"
)

// ResourceKinds returns a fresh set of valid selectors even with no current
// declarations. Descriptors and history may add further adapter-specific kinds.
func ResourceKinds() map[string]bool {
	kinds := map[string]bool{GeneratedFileKind: true, ProjectPluginKind: true}
	for kind := range commonEffects {
		kinds[kind] = true
	}
	return kinds
}
