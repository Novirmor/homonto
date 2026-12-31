package main

import (
	"bytes"
	"encoding/json"
	"testing"
)

func TestNextCommandRoutesTheSessionLoop(t *testing.T) {
	for _, tc := range []struct {
		name string
		args []string
		want result
	}{
		{"start", nil, result{Step: plan}},
		{"scope accepted", []string{"--stage", "plan", "--result", "pass"}, result{Step: change}},
		{"candidate changed", []string{"--stage", "implement", "--substage", "change", "--result", "pass"}, result{Step: check}},
		{"checked", []string{"--stage", "implement", "--substage", "check", "--result", "pass"}, result{Step: review}},
		{"review finds defect", []string{"--stage", "implement", "--substage", "review", "--result", "repair"}, result{Step: change}},
		{"another task", []string{"--stage", "implement", "--substage", "review", "--result", "pass", "--more-tasks"}, result{Step: change}},
		{"last task reviewed", []string{"--stage", "implement", "--substage", "review", "--result", "pass"}, result{Step: verify}},
		{"verify finds defect", []string{"--stage", "verify", "--result", "repair"}, result{Step: change}},
		{"verification passed", []string{"--stage", "verify", "--result", "pass"}, result{Step: finish}},
		{"delivery blocked", []string{"--stage", "finish", "--result", "blocked"}, result{Step: finish, Outcome: "blocked"}},
		{"endpoint reached", []string{"--stage", "finish", "--result", "pass"}, result{Outcome: "done"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var out bytes.Buffer
			cmd := command()
			cmd.SetOut(&out)
			cmd.SetArgs(append([]string{"next", "--json"}, tc.args...))
			if err := cmd.Execute(); err != nil {
				t.Fatal(err)
			}
			var got result
			if err := json.Unmarshal(out.Bytes(), &got); err != nil || got != tc.want {
				t.Fatalf("next = %s (%v), want %+v", &out, err, tc.want)
			}
		})
	}
}

func TestNextCommandRejectsIncompleteReports(t *testing.T) {
	for _, args := range [][]string{
		{"--result", "pass"},
		{"--stage", "implement", "--result", "pass"},
		{"--stage", "verify", "--result", "pass", "--more-tasks"},
		{"--stage", "finish", "--result", "repair"},
		{"--stage", "finish"},
	} {
		cmd := command()
		cmd.SetErr(&bytes.Buffer{})
		cmd.SetArgs(append([]string{"next", "--json"}, args...))
		if err := cmd.Execute(); err == nil {
			t.Errorf("accepted %v", args)
		}
	}
}
