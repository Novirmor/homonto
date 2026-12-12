package cli

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Novirmor/homonto/internal/hostruntime"
)

func TestUserStatusLineKeepsTheUsersOwnRows(t *testing.T) {
	home := t.TempDir()
	write := func(settings string) {
		if err := os.MkdirAll(filepath.Join(home, ".claude"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(home, ".claude", "settings.json"), []byte(settings), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	ctx := context.Background()
	if got := userStatusLine(ctx, home, nil); got != "" {
		t.Fatalf("no settings: %q", got)
	}
	write(`{"statusLine":{"type":"command","command":"cat; echo; echo hud row 2"}}`)
	if got := userStatusLine(ctx, home, []byte(`hud row 1`)); got != "hud row 1\nhud row 2" {
		t.Fatalf("the user's command must get the same input and keep its rows: %q", got)
	}
	write(`{"statusLine":{"type":"command","command":"homonto runtime statusline --config /x"}}`)
	if got := userStatusLine(ctx, home, nil); got != "" {
		t.Fatalf("homonto must not run itself: %q", got)
	}
	write(`{"statusLine":{"type":"command","command":"exit 3"}}`)
	if got := userStatusLine(ctx, home, nil); got != "" {
		t.Fatalf("a failing command shows nothing: %q", got)
	}
}

func TestStatusLineRowsFollowFlags(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	cfg := filepath.Join(t.TempDir(), "homonto.toml")
	if err := os.WriteFile(cfg, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	run := func(flags ...string) string {
		t.Helper()
		cmd := runtimeStatusLineCmd()
		var out bytes.Buffer
		cmd.SetOut(&out)
		cmd.SetIn(strings.NewReader("{}"))
		cmd.SetArgs(append([]string{"--config", cfg}, flags...))
		if err := cmd.ExecuteContext(context.Background()); err != nil {
			t.Fatal(err)
		}
		return out.String()
	}
	if got := run("--hud"); got != hostruntime.HUDPlaceholder+"\n" {
		t.Fatalf("hud only: %q", got)
	}
	if got := run("--workflow", "--hud"); !strings.HasPrefix(got, "homonto") || !strings.HasSuffix(got, "\n"+hostruntime.HUDPlaceholder+"\n") {
		t.Fatalf("workflow then hud: %q", got)
	}
	if got := run(); got != "" {
		t.Fatalf("no rows requested: %q", got)
	}
}
