package cli

import (
	"context"
	"os"
	"path/filepath"
	"testing"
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
