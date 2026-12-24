package ontocli

import (
	"fmt"
	"strings"

	"github.com/Novirmor/homonto/internal/engines/onto/state"

	"github.com/Novirmor/homonto/internal/integrationrecord"
	"github.com/Novirmor/homonto/internal/workspace"
	"github.com/spf13/cobra"
)

type integrationCompletion struct {
	dir, repo, receipt, head string
}

func completeIntegrationCmd() *cobra.Command {
	var opts integrationCompletion
	cmd := &cobra.Command{
		Use:   "complete-integration <change>",
		Short: "Record the completed local merge or opened pull request for an archived change",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return opts.run(cmd, args[0])
		},
	}
	cmd.Flags().StringVar(&opts.dir, "dir", ".", "workspace root containing the archive")
	cmd.Flags().StringVar(&opts.repo, "repo", "", "receipt repository (required for multiple explicit repos; legacy default: config)")
	cmd.Flags().StringVar(&opts.receipt, "receipt", "", "merge:<commit-sha>, unchanged:<receiving-commit-sha>, pr:<https-url>, or squash-pr:<github-pr-url>")
	cmd.Flags().StringVar(&opts.head, "head", "", "canonical PR head reported by the publication tool (required for explicit sources; no network verification)")
	_ = cmd.MarkFlagRequired("receipt")
	return cmd
}

// Work on a copy: inferred aliases and canonical receipts belong to this
// invocation, not the command's flag values.
func (c integrationCompletion) run(cmd *cobra.Command, name string) error {
	dir := c.dir
	if err := ontoFramework.Gate(dir); err != nil {
		return err
	}
	if err := ontoFramework.ValidChangeName(name); err != nil {
		return err
	}
	if c.receipt == "" {
		return fmt.Errorf("onto complete-integration: --receipt is required")
	}
	unlockWs, err := lockOnto(dir)
	if err != nil {
		return err
	}
	defer unlockWs()
	// The load → validate → save sequence must be serialized against a
	// concurrent completion: two unlocked runs could both accept
	// different receipts and the last rename would win.
	lock, err := acquireSpecMergeLock(dir)
	if err != nil {
		return fmt.Errorf("onto complete-integration: %w", err)
	}
	defer lock.Release()
	archiveDir, st, err := locateArchive(dir, name)
	if err != nil {
		return fmt.Errorf("onto complete-integration: %w", err)
	}
	if !st.Archived {
		return fmt.Errorf("onto complete-integration: archive for %q is not marked archived; run `onto close %s` to recover it first", name, name)
	}
	record, ok, err := integrationrecord.Load(archiveDir, name)
	if err != nil {
		return fmt.Errorf("onto complete-integration: %w", err)
	}
	if !ok {
		return fmt.Errorf("onto complete-integration: archive has no integration record (legacy archives are already terminal)")
	}
	if err := validateIntegrationRecord(st, record); err != nil {
		return fmt.Errorf("onto complete-integration: %w", err)
	}
	if st.RepoMode == "legacy" || (st.RepoMode == "" && len(st.Repos) > 0) {
		if _, err := stateSourceDirs(dir, st); err != nil {
			return fmt.Errorf("onto complete-integration: %w", err)
		}
	}
	if c.repo == "" && st.RepoMode == "explicit" {
		if len(st.Repos) != 1 {
			return fmt.Errorf("onto complete-integration: --repo is required for a multi-repository change")
		}
		c.repo = st.Repos[0]
	}
	return c.complete(cmd, archiveDir, st, record)
}

func (c integrationCompletion) complete(cmd *cobra.Command, archiveDir string, st ontostate.State, record integrationrecord.Record) error {
	entry, err := findEntry(record, c.repo)
	if err != nil {
		return fmt.Errorf("onto complete-integration: %w", err)
	}
	if strings.HasPrefix(c.receipt, "squash-pr:") && strings.HasPrefix(entry.Receipt, c.receipt+"#") {
		c.receipt = entry.Receipt
	}
	if entry.Receipt == c.receipt && c.head != "" && c.head != entry.PublicationHead {
		return fmt.Errorf("onto complete-integration: publication head cannot replace an existing receipt")
	}
	if entry.Receipt == c.receipt && st.RepoMode != "explicit" {
		fmt.Fprintf(cmd.OutOrStdout(), "%s: integration already complete for repository %s (%s)\n", record.Change, entryDisplayName(c.repo), c.receipt)
		return nil
	}
	if entry.Receipt != "" && entry.Receipt != c.receipt {
		return fmt.Errorf("onto complete-integration: repository %s already completed with a different receipt", entryDisplayName(c.repo))
	}
	repoDir, err := c.sourceDir(st)
	if err != nil {
		return err
	}
	// Explicit sources must be revalidated even on a receipt replay.
	if err := validateIntegrationSource(c.dir, repoDir, st, entry); err != nil {
		return err
	}
	if err := c.validateReceipt(cmd, repoDir, st.RepoMode == "explicit", record, entry); err != nil {
		return fmt.Errorf("onto complete-integration: %w", err)
	}
	return c.save(cmd, archiveDir, record)
}

func (c integrationCompletion) sourceDir(st ontostate.State) (string, error) {
	if c.repo == "" {
		return c.dir, nil
	}
	layout, err := workspace.LoadRoot(c.dir)
	if err != nil {
		return "", fmt.Errorf("onto complete-integration: %w", err)
	}
	repoDir := layout.Repos[c.repo]
	if repoDir == "" {
		return "", fmt.Errorf("repository %q is no longer declared", c.repo)
	}
	if st.RepoMode == "explicit" {
		identity, err := sourceIdentity(repoDir)
		if err != nil || identity != st.RepoBases[c.repo].GitCommonDir {
			return "", fmt.Errorf("repository %s: Git identity does not match state", c.repo)
		}
	}
	return repoDir, nil
}

// Publication is never inferred from a moving branch or a URL alone.
func (c *integrationCompletion) validateReceipt(cmd *cobra.Command, repoDir string, explicit bool, record integrationrecord.Record, entry integrationrecord.Entry) error {
	var err error
	switch {
	case strings.HasPrefix(c.receipt, "squash-pr:"):
		if record.Mode != "pr" || !explicit {
			return fmt.Errorf("squash-pr requires PR integration with an explicit source")
		}
		if c.head != "" {
			return fmt.Errorf("--head is not valid for a squash-pr receipt")
		}
		c.receipt, err = validateSquashPR(c.dir, repoDir, c.receipt, entry)
	case strings.HasPrefix(c.receipt, "unchanged:"):
		c.receipt, err = validateUnchangedReceipt(repoDir, c.receipt, entry)
	case record.Mode == "merge":
		c.receipt, err = validateMergeReceipt(c.dir, repoDir, c.receipt, entry)
	case strings.HasPrefix(c.receipt, "pr:"):
		if err := c.validatePublicationHead(repoDir, explicit, record.Change, entry); err != nil {
			return err
		}
		fmt.Fprintln(cmd.ErrOrStderr(), "PR URL/head recorded as an external claim; remote publication is not verified by onto")
	}
	if err != nil {
		return err
	}
	if c.head != "" && !strings.HasPrefix(c.receipt, "pr:") {
		return fmt.Errorf("--head is only valid for a PR receipt")
	}
	return nil
}

func (c *integrationCompletion) validatePublicationHead(repoDir string, explicit bool, name string, entry integrationrecord.Entry) error {
	if c.head == "" {
		c.head = entry.PublicationHead
	}
	if c.head == "" {
		if explicit && entry.Receipt == "" {
			return fmt.Errorf("PR receipt requires --head <canonical-commit> reported by the publication tool; inspect the pinned source with `onto state %s --json` before publishing", name)
		}
		return nil
	}
	if !fullCommitID.MatchString(c.head) {
		return fmt.Errorf("--head must be a canonical commit id")
	}
	if err := integrationCandidateIntact(c.dir, repoDir, entry, c.head); err != nil {
		return fmt.Errorf("PR head: %w", err)
	}
	return nil
}

func (c integrationCompletion) save(cmd *cobra.Command, archiveDir string, record integrationrecord.Record) error {
	completed, err := record.CompleteFor(c.repo, c.receipt)
	if err != nil {
		return fmt.Errorf("onto complete-integration: %w", err)
	}
	for i := range completed.Repositories {
		if completed.Repositories[i].Alias == c.repo && c.head != "" {
			completed.Repositories[i].PublicationHead = c.head
		}
	}
	if err := integrationrecord.Save(archiveDir, completed); err != nil {
		return fmt.Errorf("onto complete-integration: %w", err)
	}
	status := "pending"
	if completed.Status == integrationrecord.StatusComplete {
		status = "complete"
	}
	fmt.Fprintf(cmd.OutOrStdout(), "%s: integration %s for repository %s (%s)\n", record.Change, status, entryDisplayName(c.repo), c.receipt)
	return nil
}

func findEntry(record integrationrecord.Record, alias string) (integrationrecord.Entry, error) {
	for _, entry := range record.Repositories {
		if entry.Alias == alias {
			return entry, nil
		}
	}
	return integrationrecord.Entry{}, fmt.Errorf("integration record has no repository entry %q", entryDisplayName(alias))
}

func entryDisplayName(alias string) string {
	if alias == "" {
		return "config"
	}
	return alias
}
