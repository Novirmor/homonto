// Package ocpolicy checks the OpenCode 2 frontmatter delivered to the host.
package ocpolicy

import (
	"bytes"
	"regexp"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

type Rule struct {
	Action, Resource, Effect string
	pattern                  *regexp.Regexp
}
type Rules []Rule

// Parse groups rules by action, preserving the order of each action's rules.
func Parse(t testing.TB, agent []byte) map[string]Rules {
	t.Helper()
	parts := bytes.SplitN(agent, []byte("---\n"), 3)
	var header struct {
		Permissions Rules
		Permission  any
		Variant     any
	}
	if len(parts) != 3 || yaml.Unmarshal(parts[1], &header) != nil || len(header.Permissions) == 0 || header.Permission != nil || header.Variant != nil {
		t.Fatalf("expected native OpenCode agent permissions: %s", agent)
	}
	out := make(map[string]Rules)
	for _, rule := range header.Permissions {
		if rule.Action == "" || rule.Resource == "" || (rule.Effect != "allow" && rule.Effect != "ask" && rule.Effect != "deny") {
			t.Fatalf("invalid permission: %+v", rule)
		}
		out[rule.Action] = append(out[rule.Action], rule)
	}
	return out
}

func (rules Rules) Exact(resource string) string {
	for i := len(rules) - 1; i >= 0; i-- {
		if rules[i].Resource == resource {
			return rules[i].Effect
		}
	}
	return ""
}

// Match evaluates an individual permission request, not the shell scanner.
func (rules Rules) Match(request string) string {
	for i := len(rules) - 1; i >= 0; i-- {
		rule := &rules[i]
		if rule.pattern == nil {
			expr := strings.ReplaceAll(regexp.QuoteMeta(rule.Resource), `\*`, ".*")
			expr = strings.ReplaceAll(expr, `\?`, ".")
			rule.pattern = regexp.MustCompile("(?s)^" + expr + "$")
		}
		if rule.pattern.MatchString(request) {
			return rule.Effect
		}
	}
	return ""
}
