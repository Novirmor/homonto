package convert

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/Novirmor/homonto/internal/engines/onto/state"
	"github.com/Novirmor/homonto/internal/engines/to/state"
	"github.com/Novirmor/homonto/internal/writepoint"
)

func generate(spec directionSpec, work string, m manifest) error {
	snap := filepath.Join(work, controlDir, snapshotsDir, m.OperationID, spec.from.workflow)
	if err := validateSource(spec, snap, m.Source); err != nil {
		return err
	}
	// The event receipt is written before the framework files so an
	// interrupted generate is regenerated wholesale anyway.
	switch spec.name {
	case Promote:
		st, err := tostate.Load(filepath.Join(snap, "to-state.yaml"))
		if err != nil {
			return fmt.Errorf("promote: regenerating onto state: %w", err)
		}
		plan := ""
		if b, err := os.ReadFile(filepath.Join(snap, "plan.md")); err == nil {
			plan = string(b)
		}
		ost := ontostate.State{
			SchemaVersion: ontostate.CurrentSchemaVersion,
			Change:        m.Target,
			ID:            m.TargetIdent.OntoID,
			Workflow:      "full",
			Phase:         m.TargetIdent.Phase,
			Created:       m.TargetIdent.Created,
			Repos:         st.Repos,
		}
		if st.RepoMode == tostate.SourceExplicit || len(st.RepoBases) != 0 {
			ost.RepoMode = st.RepoMode
			ost.RepoBases = m.TargetIdent.RepoBases
			if ost.RepoMode == tostate.SourceLegacy {
				ost.BaseRef = ost.RepoBases[""].BaseRef
				ost.BaseBranch = ost.RepoBases[""].BaseBranch
			}
		}
		if err := ost.Validate(); err != nil {
			return fmt.Errorf("promote: invalid target state: %w", err)
		}
		if err := ontostate.Save(filepath.Join(work, "onto-state.yaml"), ost); err != nil {
			return err
		}
		proposal := buildProposal(m, st.Phase, plan)
		if err := writeFileExclusive(filepath.Join(work, "proposal.md"), []byte(proposal)); err != nil {
			return err
		}
	case Demote:
		st, err := ontostate.LoadChange(snap)
		if err != nil {
			return fmt.Errorf("demote: regenerating to state: %w", err)
		}
		// A shipped interrupted manifest may have chosen do from task titles
		// alone. Never install that phase without executable contracts.
		if m.TargetIdent.Phase == tostate.PhaseDo && !planTranslatable(snap) {
			m.TargetIdent.Phase = tostate.PhasePlan
		}
		tst := tostate.State{
			ID:      st.ID,
			Change:  m.Target,
			Phase:   m.TargetIdent.Phase,
			Created: m.TargetIdent.Created,
			Repos:   st.Repos,
		}
		if st.RepoMode != "" {
			tst.SchemaVersion = tostate.ScopeSchemaVersion
			tst.RepoMode = st.RepoMode
			tst.RepoBases = make(map[string]tostate.RepoBase, len(st.RepoBases))
			for alias, base := range st.RepoBases {
				if st.RepoMode == tostate.SourceLegacy && alias == "" {
					if st.BaseRef != "" {
						base.BaseRef = st.BaseRef
					}
					if st.BaseBranch != "" {
						base.BaseBranch = st.BaseBranch
					}
				}
				tst.RepoBases[alias] = tostate.RepoBase(base)
			}
		}
		if err := tst.Validate(); err != nil {
			return fmt.Errorf("demote: invalid target state: %w", err)
		}
		if err := tostate.Save(filepath.Join(work, "to-state.yaml"), tst); err != nil {
			return err
		}
		plan := buildToPlan(m, st.Phase, snap)
		if err := writeFileExclusive(filepath.Join(work, "plan.md"), []byte(plan)); err != nil {
			return err
		}
	}
	return writeReceipt(spec, work, m)
}

// writeReceipt finalizes the control plane: lineage, the event receipt, and
// — for the demote direction — the recorded prior onto id.
func writeReceipt(spec directionSpec, work string, m manifest) error {
	ctl := filepath.Join(work, controlDir)
	tgtDigest, err := digestActive(work)
	if err != nil {
		return err
	}
	lin := m.Lineage
	if len(lin.Events) == 0 {
		lin.Events = []string{}
	}
	lin.Events = append(lin.Events, m.OperationID)
	lin.CurrentWorkflow = spec.to.workflow
	data, err := json.MarshalIndent(lin, "", "  ")
	if err != nil {
		return err
	}
	if err := writepoint.MkdirAll(filepath.Join(ctl, eventsDir), 0o755); err != nil {
		return err
	}
	if err := writepoint.WriteFile(filepath.Join(ctl, lineageFile), data, 0o644); err != nil {
		return err
	}
	_, repos, ontoID, err := sourceFacts(spec, filepath.Join(ctl, snapshotsDir, m.OperationID, spec.from.workflow))
	if err != nil {
		return err
	}
	e := event{
		SchemaVersion:  schemaVersion,
		OperationID:    m.OperationID,
		Direction:      spec.name,
		At:             m.At,
		From:           endpoint{Workflow: spec.from.workflow, Name: m.Source, Phase: m.SourcePhase, Digest: m.SourceDigest},
		To:             endpoint{Workflow: spec.to.workflow, Name: m.Target, Phase: m.TargetIdent.Phase, Digest: tgtDigest},
		Repos:          repos,
		OntoID:         ontoID,
		TargetIdentity: m.TargetIdent,
	}
	// Legacy adoption is noted when a legacy snapshot was relocated.
	if _, err := os.Lstat(filepath.Join(ctl, snapshotsDir, m.OperationID+"-legacy")); err == nil {
		e.Legacy = true
	}
	edata, err := json.MarshalIndent(e, "", "  ")
	if err != nil {
		return err
	}
	return writepoint.WriteFile(filepath.Join(ctl, eventsDir, m.OperationID+".json"), edata, 0o644)
}

// authenticate verifies a staging directory end to end: regular owned
// objects only, expected layout, real directories, and the staged snapshot
// hashing exactly to the manifest's recorded bytes.
func authenticate(spec directionSpec, stg string, m manifest) error {
	for p := stg; p != filepath.Dir(p); p = filepath.Dir(p) {
		fi, err := os.Lstat(p)
		if err != nil {
			return fmt.Errorf("%s: staging %s unreadable: %w", spec.name, p, err)
		}
		if !fi.IsDir() || fi.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("%s: %s is not a real directory; refusing tampered staging", spec.name, p)
		}
	}
	entries, err := os.ReadDir(stg)
	if err != nil {
		return err
	}
	names := []string{}
	for _, e := range entries {
		names = append(names, e.Name())
	}
	sort.Strings(names)
	if strings.Join(names, ",") != manifestFile+",work" {
		return fmt.Errorf("%s: staging %s holds unexpected entries %v; refusing", spec.name, stg, names)
	}
	wfi, err := os.Lstat(filepath.Join(stg, "work"))
	if err != nil || !wfi.IsDir() {
		return fmt.Errorf("%s: staging %s has no real work/ directory; refusing", spec.name, stg)
	}
	snap := filepath.Join(stg, "work", controlDir, snapshotsDir, m.OperationID, spec.from.workflow)
	got, digest, err := snapshotTree(snap)
	if err != nil {
		return err
	}
	// The snapshot must hold the source's state file at all — an empty or
	// gutted tree with an empty manifest hash set must not authenticate.
	hasState := false
	for _, state := range sourceStateFiles(spec) {
		if _, ok := got[state]; ok {
			hasState = true
			break
		}
	}
	if !hasState {
		return fmt.Errorf("%s: staged snapshot has no supported source state; refusing tampered staging", spec.name)
	}
	for path, want := range m.SourceHashes {
		if got[path] != want {
			return fmt.Errorf("%s: staged %s does not match its manifest hash; refusing tampered staging", spec.name, path)
		}
	}
	if len(got) != len(m.SourceHashes) {
		return fmt.Errorf("%s: staged tree holds %d files, manifest recorded %d; refusing", spec.name, len(got), len(m.SourceHashes))
	}
	_ = digest
	return nil
}

// sourceStateFiles names the state files a staged snapshot of this
// direction's source must contain (LoadChange accepts the legacy name).
func sourceStateFiles(spec directionSpec) []string {
	if spec.name == Promote {
		return []string{"to-state.yaml"}
	}
	return []string{"onto-state.yaml", "state.yaml"}
}

// readManifest loads a staging manifest; ok=false when the directory has
// none (interrupted before the manifest write — safe to remove and redo).
func readManifest(spec directionSpec, stg string) (manifest, bool, error) {
	mpath := filepath.Join(stg, manifestFile)
	fi, err := os.Lstat(mpath)
	if os.IsNotExist(err) {
		// Half-created staging: no manifest, nothing moved yet. Remove it
		// only when it cannot hold user bytes.
		if onlySafeScratch(stg) {
			_ = writepoint.RemoveAll(stg)
		}
		return manifest{}, false, nil
	}
	if err != nil {
		return manifest{}, false, err
	}
	if !fi.Mode().IsRegular() {
		return manifest{}, false, fmt.Errorf("%s: staging manifest %s is not a regular file; refusing", spec.name, mpath)
	}
	data, err := os.ReadFile(mpath)
	if err != nil {
		return manifest{}, false, err
	}
	var m manifest
	if err := json.Unmarshal(data, &m); err != nil {
		return manifest{}, false, fmt.Errorf("%s: malformed manifest in %s: %w", spec.name, stg, err)
	}
	if m.SchemaVersion != schemaVersion {
		return manifest{}, false, fmt.Errorf("%s: manifest schema %d in %s is not %d", spec.name, m.SchemaVersion, stg, schemaVersion)
	}
	if m.OperationID != filepath.Base(stg) {
		return manifest{}, false, fmt.Errorf("%s: staging %s does not match its manifest operation id %q; refusing", spec.name, stg, m.OperationID)
	}
	return m, true, nil
}

// onlySafeScratch reports whether an unmanifested staging tree holds
// nothing beyond empty scratch structure — the only case auto-removal is
// allowed. Anything else is left for manual recovery.
func onlySafeScratch(stg string) bool {
	entries, err := os.ReadDir(stg)
	if err != nil {
		return false
	}
	for _, e := range entries {
		if e.Name() == "work" && e.IsDir() {
			inner, err := os.ReadDir(filepath.Join(stg, "work"))
			if err != nil || len(inner) != 0 {
				return false
			}
			continue
		}
		return false
	}
	return true
}

func writeFileExclusive(path string, data []byte) error {
	f, err := writepoint.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if err != nil {
		return fmt.Errorf("convert: writing %s: %w", path, err)
	}
	if _, err := f.Write(data); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

// snapshotTree digests every regular file under root, keyed by
// slash-relative path, EXCLUDING the .workflow control plane (whose contents
// are receipts, not active bytes) and any top-level names in skipTop (the
// legacy provenance directories, which adoption relocates). Symlinks and
// other irregular objects are refused — conversions move real bytes only.
func snapshotTree(root string, skipTop ...string) (map[string]string, string, error) {
	out := map[string]string{}
	skip := map[string]bool{}
	for _, s := range skipTop {
		if s != "" {
			skip[s] = true
		}
	}
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if d.Name() == controlDir && p != root {
				return filepath.SkipDir
			}
			if p != root && skip[d.Name()] && filepath.Dir(p) == root {
				return filepath.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() {
			return fmt.Errorf("convert: %s inside a converted workspace is not a regular file", p)
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return err
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		sum := sha256.Sum256(data)
		out[filepath.ToSlash(rel)] = hex.EncodeToString(sum[:])
		return nil
	})
	if err != nil {
		return nil, "", err
	}
	return out, digestOf(out), nil
}

// digestActive hashes the generated target's active files (the same
// exclusion applies) into one stable digest string.
func digestActive(root string) (string, error) {
	_, digest, err := snapshotTree(root)
	return digest, err
}

// digestOf folds a hash set into one deterministic digest.
func digestOf(files map[string]string) string {
	names := make([]string, 0, len(files))
	for n := range files {
		names = append(names, n)
	}
	sort.Strings(names)
	h := sha256.New()
	for _, n := range names {
		h.Write([]byte(n))
		h.Write([]byte{0})
		h.Write([]byte(files[n]))
		h.Write([]byte{0})
	}
	return "sha256:" + hex.EncodeToString(h.Sum(nil))
}
