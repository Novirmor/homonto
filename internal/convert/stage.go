package convert

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"github.com/Novirmor/homonto/internal/engines/onto/state"
	"github.com/Novirmor/homonto/internal/engines/to/state"
	"github.com/Novirmor/homonto/internal/opid"
	"github.com/Novirmor/homonto/internal/writepoint"
)

func stagingRoot(spec directionSpec, wfRoot string) string {
	return filepath.Join(wfRoot, spec.from.stageName)
}

// findOrStage returns the staging directory and manifest for this
// conversion, resuming a matching interrupted one.
func findOrStage(spec directionSpec, root, wfRoot, srcDir, source, target string, ops opid.Supplier) (string, manifest, bool, error) {
	base := stagingRoot(spec, wfRoot)
	entries, err := os.ReadDir(base)
	if err != nil && !os.IsNotExist(err) {
		return "", manifest{}, false, err
	}
	for _, e := range entries {
		stg := filepath.Join(base, e.Name())
		m, ok, err := readManifest(spec, stg)
		if err != nil {
			return "", manifest{}, false, err
		}
		if !ok {
			continue
		}
		if m.Direction != spec.name || m.Source != source || m.Target != target {
			// Unrelated staging: leave for its own retry or the user.
			continue
		}
		if m.Kind == "restore" {
			// resumeRestore owns restore staging. Never discard a workspace whose
			// source may already have moved into it.
			continue
		}
		// Matching staging: authenticate before resuming.
		if err := authenticate(spec, stg, m); err != nil {
			return "", manifest{}, false, err
		}
		// Drop stale generated files; imported bytes are verified by hash.
		for _, f := range generatedFiles(spec) {
			_ = writepoint.Remove(filepath.Join(stg, "work", f))
		}
		return stg, m, true, nil
	}
	// Fresh staging: pre-mint every value a resume must replay verbatim.
	opID := ops.NewID()
	now := time.Now().UTC()
	srcPhase, _, srcOntoID, err := sourceFacts(spec, srcDir)
	if err != nil {
		return "", manifest{}, false, err
	}
	lin := lineage{SchemaVersion: schemaVersion, LineageID: ops.NewID(), Created: now.Format("2006-01-02"), CurrentWorkflow: spec.to.workflow}
	if prior, ok, err := loadLineage(srcDir); err != nil {
		return "", manifest{}, false, err
	} else if ok {
		lin.LineageID = prior.LineageID
		lin.Created = prior.Created
		lin.Events = prior.Events
	}
	tid := targetIdentity{
		Phase:   targetPhase(spec, srcPhase, srcDir),
		Created: now.Format("2006-01-02"),
	}
	tid.OntoID = srcOntoID
	if spec.name == Promote {
		if tid.OntoID == "" {
			tid.OntoID = ontostate.NewID()
		}
		tid.RepoBases, err = promotionBases(root, srcDir)
		if err != nil {
			return "", manifest{}, false, err
		}
	}
	hashes, digest, err := snapshotTree(srcDir, legacyImportDir(spec))
	if err != nil {
		return "", manifest{}, false, err
	}
	m := manifest{
		SchemaVersion: schemaVersion,
		Kind:          "convert",
		Direction:     spec.name,
		Source:        source,
		Target:        target,
		OperationID:   opID,
		At:            now.Format(time.RFC3339),
		Lineage:       lin,
		SourcePhase:   srcPhase,
		TargetIdent:   tid,
		SourceDigest:  digest,
		SourceHashes:  hashes,
	}
	stg := filepath.Join(base, opID)
	if err := writepoint.MkdirAll(base, 0o755); err != nil {
		return "", manifest{}, false, err
	}
	if err := writepoint.Mkdir(stg, 0o700); err != nil {
		return "", manifest{}, false, fmt.Errorf("%s: staging: %w", spec.name, err)
	}
	data, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return "", manifest{}, false, err
	}
	if err := writeFileExclusive(filepath.Join(stg, manifestFile), data); err != nil {
		return "", manifest{}, false, err
	}
	return stg, m, false, nil
}

// sourceFacts extracts the phase, selected repos, and stable workflow id.
func sourceFacts(spec directionSpec, srcDir string) (phase string, repos []string, ontoID string, err error) {
	switch spec.name {
	case Promote:
		st, err := tostate.Load(filepath.Join(srcDir, "to-state.yaml"))
		if err != nil {
			return "", nil, "", err
		}
		if st.ID == "" {
			// Shipped demotions kept the onto identity in the receipt only.
			if e, ok, err := latestEvent(srcDir); err != nil {
				return "", nil, "", err
			} else if ok && e.Direction == Demote && e.To.Name == st.Change {
				st.ID = e.OntoID
			}
		}
		return st.Phase, st.Repos, st.ID, nil
	case Demote:
		st, err := ontostate.LoadChange(srcDir)
		if err != nil {
			return "", nil, "", err
		}
		return st.Phase, st.Repos, st.ID, nil
	}
	return "", nil, "", fmt.Errorf("convert: unknown direction %q", spec.name)
}

// targetPhase maps the source phase onto the destination workflow's phases.
// Demotion into do requires the onto tasks to translate into a contract-
// clean `to` plan; otherwise the change restarts at plan.
func targetPhase(spec directionSpec, srcPhase, srcDir string) string {
	if spec.name == Promote {
		return "open" // promotion claims no design or verification
	}
	switch srcPhase {
	case "build", "verify":
		if planTranslatable(srcDir) {
			return tostate.PhaseDo
		}
		return tostate.PhasePlan
	default:
		return tostate.PhasePlan
	}
}

// buildWork assembles the future target directory in staging: the source
// workspace moves whole (one atomic rename) under the control plane's
// snapshots, then any prior control plane (or legacy imported-* history) is
// lifted out flat so history appends instead of nesting.
func buildWork(spec directionSpec, work, srcDir string, m manifest) error {
	if err := writepoint.MkdirAll(work, 0o755); err != nil {
		return err
	}
	ctl := filepath.Join(work, controlDir)
	snapRoot := filepath.Join(ctl, snapshotsDir)
	if err := writepoint.MkdirAll(snapRoot, 0o755); err != nil {
		return err
	}

	// 1. One atomic move: the source becomes this operation's snapshot.
	snap := filepath.Join(snapRoot, m.OperationID, spec.from.workflow)
	if err := writepoint.MkdirAll(filepath.Dir(snap), 0o755); err != nil {
		return err
	}
	if err := writepoint.Rename(srcDir, snap); err != nil {
		return fmt.Errorf("%s: moving the source workspace (is <workflow-root>/%s on the same filesystem?): %w", spec.name, spec.from.dir, err)
	}

	// 2. Lift the source's own control plane out (flat adoption).
	priorCtl := filepath.Join(snap, controlDir)
	if fi, err := os.Lstat(priorCtl); err == nil && fi.IsDir() {
		if err := validateRealTree(priorCtl); err != nil {
			return fmt.Errorf("%s: unsafe prior control plane: %w", spec.name, err)
		}
		if err := moveContents(priorCtl, ctl); err != nil {
			return fmt.Errorf("%s: adopting prior history: %w", spec.name, err)
		}
		_ = writepoint.Remove(priorCtl)
	}

	// 3. Adopt legacy v0.18 imported-* provenance as a legacy snapshot; the
	// active bytes the manifest hashed exclude it, so it must leave the
	// snapshot before authentication.
	if legacy := legacyImportDir(spec); legacy != "" {
		old := filepath.Join(snap, legacy)
		if fi, err := os.Lstat(old); err == nil && fi.IsDir() {
			if err := validateRealTree(old); err != nil {
				return fmt.Errorf("%s: unsafe legacy provenance: %w", spec.name, err)
			}
			legacyID := m.OperationID + "-legacy"
			dst := filepath.Join(snapRoot, legacyID, spec.from.workflow)
			if err := writepoint.MkdirAll(dst, 0o755); err != nil {
				return err
			}
			if err := writepoint.Rename(old, filepath.Join(dst, legacy)); err != nil {
				return fmt.Errorf("%s: adopting legacy %s: %w", spec.name, legacy, err)
			}
		}
	}
	return nil
}

// legacyImportDir names the v0.18 provenance directory a source may carry.
func legacyImportDir(spec directionSpec) string {
	if spec.name == Demote {
		return "imported-to" // an onto change promoted before the lineage store
	}
	return "imported-onto" // a to change demoted before the lineage store
}

// moveContents moves every entry of src into dst (both must exist),
// merging recursively when an entry exists as a directory on both sides.
func moveContents(src, dst string) error {
	entries, err := os.ReadDir(src)
	if err != nil {
		return err
	}
	for _, e := range entries {
		s := filepath.Join(src, e.Name())
		d := filepath.Join(dst, e.Name())
		sfi, err := os.Lstat(s)
		if err != nil {
			return err
		}
		if !sfi.IsDir() && !sfi.Mode().IsRegular() {
			return fmt.Errorf("%s is not a real directory or regular file", s)
		}
		if fi, err := os.Lstat(d); err == nil && fi.IsDir() && sfi.IsDir() {
			if err := moveContents(s, d); err != nil {
				return err
			}
			continue
		}
		if err := writepoint.Rename(s, d); err != nil {
			return err
		}
	}
	return nil
}

// validateRealTree rejects any non-directory/non-regular object before the
// control plane is moved into a location later written by the engine. In
// particular this prevents a carried lineage or receipt symlink from turning
// a subsequent os.WriteFile into an outside-workspace write.
func validateRealTree(root string) error {
	return filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || d.Type().IsRegular() {
			return nil
		}
		return fmt.Errorf("%s is not a real directory or regular file", p)
	})
}

// generate (re)writes the canonical target state and documents from the
// snapshot plus the manifest's pre-minted identity. Deterministic given the
// manifest.
