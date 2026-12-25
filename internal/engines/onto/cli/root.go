package ontocli

import (
	"github.com/Novirmor/homonto/internal/buildinfo"
	"github.com/Novirmor/homonto/internal/fsutil"
	"github.com/Novirmor/homonto/internal/workflowcleanup"
	"github.com/Novirmor/homonto/internal/workspace"
	"github.com/spf13/cobra"
)

// Version is the onto build version. It is initialized to buildinfo.DevVersion
// (the single source of the dev literal shared by every homonto binary) and a
// constant-initialized string so the linker's -X stamp takes effect; when
// unstamped (e.g. `go install ...@tag`, which applies no ldflags) buildinfo.
// Resolve recovers the module version.
var Version = buildinfo.DevVersion

// NewRootCmd builds the root cobra command and registers subcommands.
func NewRootCmd() *cobra.Command {
	version := buildinfo.Resolve(Version, buildinfo.DevVersion)
	root := &cobra.Command{
		Use:           "onto",
		Short:         "Managed spec-driven workflow operator",
		Version:       version,
		SilenceUsage:  true,
		SilenceErrors: true,
	}
	// A --dir reached through a symlink names the same workspace root as its
	// real path; resolve it before any command checks for symlinked parents.
	root.PersistentPreRun = func(cmd *cobra.Command, _ []string) {
		if f := cmd.Flags().Lookup("dir"); f != nil && f.Changed {
			_ = f.Value.Set(fsutil.RealDir(f.Value.String()))
		}
	}

	root.AddCommand(&cobra.Command{
		Use:   "version",
		Short: "Print the onto version",
		RunE: func(cmd *cobra.Command, _ []string) error {
			cmd.Printf("onto %s\n", version)
			return nil
		},
	})
	root.AddCommand(statusCmd())
	root.AddCommand(graphCmd())
	root.AddCommand(initCmd())
	root.AddCommand(newCmd())
	root.AddCommand(migrateLightCmd())
	root.AddCommand(advanceCmd())
	root.AddCommand(bypassCmd())
	root.AddCommand(closeCmd())
	root.AddCommand(completeIntegrationCmd())
	root.AddCommand(abandonCmd())
	root.AddCommand(workflowcleanup.Command("onto"))
	root.AddCommand(demoteCmd())
	root.AddCommand(doctorCmd())
	root.AddCommand(setCmd())
	root.AddCommand(stateCmd())
	root.AddCommand(gateCmd())
	root.AddCommand(nextCmd())
	root.AddCommand(dirtCmd())
	root.AddCommand(scaleCmd())
	root.AddCommand(mergeDeltasCmd())
	root.AddCommand(handoffCmd())
	root.AddCommand(evidenceCmd())
	root.AddCommand(traceCmd())
	workspace.AttachHistory(root, "onto")
	return root
}
