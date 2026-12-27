package config

import "testing"

func TestInstallationTargets(t *testing.T) {
	for _, tool := range HarnessIDs() {
		cfg := Config{Packages: map[string]Resource{"h": {Source: "builtin:h", Targets: []string{tool}}}}
		for _, other := range HarnessIDs() {
			i, err := cfg.InstallationFor(other)
			if err != nil {
				t.Fatal(err)
			}
			want := other == tool
			if i.Runtime != want || (len(i.Hosts) > 0) != want || (i.Coordinator == "homonto") != want || (i.Roles["h-analyst"] != "") != want {
				t.Errorf("%s targeted %s: %+v", other, tool, i)
			}
		}
	}
}

func TestInstallationExplicitRolesAndDisabledPlugin(t *testing.T) {
	off := false
	cfg := Config{
		Packages:  map[string]Resource{"h": {Source: "builtin:h"}},
		Subagents: map[string]Subagent{"chief": {Source: "builtin:homonto"}, "backup": {Source: "builtin:safeguard_fallback", Repo: "app"}},
		Plugins:   Plugins{OpenCode: map[string]Plugin{PluginHomonto: {Source: PluginHomonto, Enabled: &off}}},
	}
	inst, err := cfg.InstallationFor(HarnessOpenCode)
	if err != nil {
		t.Fatal(err)
	}
	if inst.Coordinator != "chief" || inst.Roles["safeguard_fallback"] != "" || inst.Runtime || len(inst.Hosts) > 0 {
		t.Fatalf("unexpected installation: %+v", inst)
	}
}
