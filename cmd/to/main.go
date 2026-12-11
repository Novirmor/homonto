package main

import (
	"errors"
	"fmt"
	"os"

	"github.com/Novirmor/homonto/internal/engines/to/cli"
	"github.com/Novirmor/homonto/internal/fsutil"
)

func main() {
	// Resolve a symlinked working directory before any path is read; a
	// failure here surfaces from the command that needs the path.
	_ = fsutil.UseRealWorkingDirectory()
	if err := tocli.NewRootCmd().Execute(); err != nil {
		// doctor --quiet's contract is exit-code-only: print nothing, so a hook
		// capturing stderr sees nothing either.
		if !errors.Is(err, tocli.ErrQuietFindings) {
			fmt.Fprintln(os.Stderr, "error:", err)
		}
		os.Exit(1)
	}
}
