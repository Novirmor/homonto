package cli

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestFinalSkepticStdout(t *testing.T) {
	const helper = "HOMONTO_FINAL_SKEPTIC_TEST_CONFIG"
	if cfg := os.Getenv(helper); cfg != "" {
		os.Exit(Execute([]string{"final-skeptic", "no", "--config", cfg}))
	}
	cfg := filepath.Join(t.TempDir(), "homonto.toml")
	if err := os.WriteFile(cfg, []byte("[workflow.final_skeptic_by_engine]\nno='auto'\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(os.Args[0], "-test.run=^TestFinalSkepticStdout$")
	cmd.Env = append(os.Environ(), helper+"="+cfg)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil || string(out) != "auto\n" || stderr.Len() != 0 {
		t.Fatalf("final-skeptic: %v, stdout %q, stderr %q", err, out, stderr.String())
	}
}

func TestFinalSkepticCommand(t *testing.T) {
	for _, tc := range []struct {
		value, want string
		invalid     bool
	}{
		{"", "one\n", false},
		{"off", "off\n", false},
		{"one", "one\n", false},
		{"two", "two\n", false},
		{"auto", "auto\n", false},
		{"invalid", "", true},
	} {
		t.Run(tc.value, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "homonto.toml")
			body := "[workflow]\n"
			if tc.value != "" {
				body += "final_skeptic='" + tc.value + "'\n"
			}
			if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
				t.Fatal(err)
			}
			cmd := NewRootCmd()
			var out bytes.Buffer
			cmd.SetOut(&out)
			cmd.SetArgs([]string{"final-skeptic", "--config", path})
			err := cmd.Execute()
			if tc.invalid {
				if err == nil || !strings.Contains(err.Error(), "workflow.final_skeptic") {
					t.Fatalf("error = %v", err)
				}
				return
			}
			if err != nil || out.String() != tc.want {
				t.Fatalf("output %q error %v", out.String(), err)
			}
		})
	}
}

func TestFinalSkepticCommandEngineDefaults(t *testing.T) {
	path := filepath.Join(t.TempDir(), "homonto.toml")
	if err := os.WriteFile(path, []byte("[workflow]\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for engine, want := range map[string]string{"onto": "two\n", "no": "off\n", "to": "one\n"} {
		cmd := NewRootCmd()
		var out bytes.Buffer
		cmd.SetOut(&out)
		cmd.SetArgs([]string{"final-skeptic", engine, "--config", path})
		if err := cmd.Execute(); err != nil || out.String() != want {
			t.Fatalf("%s: got %q, err %v", engine, out.String(), err)
		}
	}
}

func TestFinalSkepticCommandEngineOverrides(t *testing.T) {
	path := filepath.Join(t.TempDir(), "homonto.toml")
	body := "[workflow]\nfinal_skeptic='auto'\n[workflow.final_skeptic_by_engine]\nno='off'\nto='one'\nonto='two'\n"
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	for engine, want := range map[string]string{"no": "off\n", "to": "one\n", "onto": "two\n", "": "one\n"} {
		cmd := NewRootCmd()
		var out bytes.Buffer
		cmd.SetOut(&out)
		args := []string{"final-skeptic"}
		if engine != "" {
			args = append(args, engine)
		}
		cmd.SetArgs(append(args, "--config", path))
		if err := cmd.Execute(); err != nil || out.String() != want {
			t.Errorf("%q: got %q, err %v", engine, out.String(), err)
		}
	}
}
