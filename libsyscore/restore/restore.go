package restore

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"syscall"
	"time"
)

type Snapshot struct {
	ID          string    `json:"id"`
	Description string    `json:"description"`
	Subvol      string    `json:"subvol"`
	SnapshotDir string    `json:"snapshot_dir"`
	CreatedAt   time.Time `json:"created_at"`
	ReadOnly    bool      `json:"read_only"`
	Auto        bool      `json:"auto,omitempty"`
}

type Manager struct {
	snapshotsDir string
	simulate     bool
	mu           sync.Mutex
	metaPath     string
	rootPrefix   string
	recovery     bool
}

func NewManager(snapshotsDir string, simulate bool) *Manager {
	if snapshotsDir == "" {
		snapshotsDir = "/.snapshots"
	}
	return &Manager{
		snapshotsDir: snapshotsDir,
		simulate:     simulate,
		metaPath:     filepath.Join(snapshotsDir, "snapshots.json"),
	}
}

// NewRecoveryManager creates a Manager for use inside the recovery
// environment (SRE): root-filesystem rollback is allowed, and SetRootPrefix
// can remap recorded absolute paths (e.g. "/") onto the mountpoint of the
// real system (e.g. "/mnt"). Snapshot metadata on disk stays canonical.
func NewRecoveryManager(snapshotsDir string) *Manager {
	m := NewManager(snapshotsDir, false)
	m.recovery = true
	return m
}

// SetRootPrefix prefixes snapshot paths loaded from metadata. Use when the
// real system is mounted somewhere other than / (SRE).
func (m *Manager) SetRootPrefix(prefix string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.rootPrefix = strings.TrimSuffix(prefix, "/")
}

func (m *Manager) Create(subvol, description string) (*Snapshot, error) {
	return m.create(subvol, description, false)
}

// CreateAuto creates an automatic (pre-transaction) snapshot, marked so that
// PruneAuto can manage its retention independently of manual snapshots.
func (m *Manager) CreateAuto(subvol, description string) (*Snapshot, error) {
	return m.create(subvol, description, true)
}

func (m *Manager) create(subvol, description string, auto bool) (*Snapshot, error) {
	if subvol == "" {
		return nil, fmt.Errorf("restore: subvol path is empty")
	}

	now := time.Now()
	id := fmt.Sprintf("snap-%d", now.UnixNano())

	// actual filesystem paths (rootPrefix applied for SRE mounts)
	opSubvol := m.rootPrefix + subvol
	snapDirOp := filepath.Join(m.snapshotsDir, id)

	// canonical paths recorded in metadata (no prefix)
	snapDirCanonical := snapDirOp
	if m.rootPrefix != "" && strings.HasPrefix(snapDirOp, m.rootPrefix+"/") {
		snapDirCanonical = snapDirOp[len(m.rootPrefix):]
	}

	snap := &Snapshot{
		ID:          id,
		Description: description,
		Subvol:      subvol,
		SnapshotDir: snapDirCanonical,
		CreatedAt:   now,
		ReadOnly:    true,
		Auto:        auto,
	}

	if m.simulate || runtime.GOOS != "linux" {
		fmt.Printf("[restore backend] simulation: btrfs subvolume snapshot -r %s %s\n", opSubvol, snapDirOp)
	} else {
		if err := os.MkdirAll(m.snapshotsDir, 0750); err != nil {
			return nil, fmt.Errorf("restore: create snapshots dir: %w", err)
		}

		cmd := exec.Command("btrfs", "subvolume", "snapshot", "-r", opSubvol, snapDirOp)
		out, err := cmd.CombinedOutput()
		if err != nil {
			return nil, fmt.Errorf("restore: btrfs snapshot: %s: %w", strings.TrimSpace(string(out)), err)
		}
	}

	if err := m.saveMeta(snap); err != nil {
		return nil, fmt.Errorf("restore: save metadata: %w", err)
	}

	return snap, nil
}

// PruneAuto deletes the oldest automatic snapshots, keeping the most recent
// `keep` ones. Manual snapshots are never touched. Deletion failures are
// logged but do not abort the prune.
func (m *Manager) PruneAuto(keep int) error {
	metas, err := m.loadMetas()
	if err != nil {
		return err
	}
	var auto []Snapshot
	for _, s := range metas {
		if s.Auto {
			auto = append(auto, s)
		}
	}
	if len(auto) <= keep {
		return nil
	}
	sort.Slice(auto, func(i, j int) bool {
		return auto[i].CreatedAt.Before(auto[j].CreatedAt)
	})
	for _, s := range auto[:len(auto)-keep] {
		if err := m.Delete(s.ID); err != nil {
			fmt.Printf("[restore backend] warning: prune auto snapshot %s: %v\n", s.ID, err)
		}
	}
	return nil
}

// FreeSpace returns the available bytes on the filesystem holding the
// snapshots directory, or -1 if it cannot be determined.
func (m *Manager) FreeSpace() int64 {
	var st syscall.Statfs_t
	if err := syscall.Statfs(m.snapshotsDir, &st); err != nil {
		return -1
	}
	return int64(st.Bavail) * int64(st.Bsize)
}

func (m *Manager) List() ([]Snapshot, error) {
	metas, err := m.loadMetas()
	if err != nil {
		return nil, err
	}

	if !m.simulate && runtime.GOOS == "linux" {
		existing := make(map[string]bool)
		entries, err := os.ReadDir(m.snapshotsDir)
		if err == nil {
			for _, e := range entries {
				if e.IsDir() {
					existing[e.Name()] = true
				}
			}
		}

		var valid []Snapshot
		for _, s := range metas {
			dirName := filepath.Base(s.SnapshotDir)
			if existing[dirName] {
				valid = append(valid, s)
			}
		}
		metas = valid
	}

	sort.Slice(metas, func(i, j int) bool {
		return metas[i].CreatedAt.After(metas[j].CreatedAt)
	})
	return metas, nil
}

func (m *Manager) Rollback(id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	snap, err := m.findSnapshotLocked(id)
	if err != nil {
		return err
	}

	// Refuse root filesystem rollback until the recovery environment (SRE)
	// exists to handle it safely. See TODOS.md "System Recovery Environment".
	if snap.Subvol == "/" && !m.recovery {
		return fmt.Errorf("restore: refusing to rollback root filesystem (use recovery environment)")
	}
	m.remapPaths(snap)

	if m.simulate || runtime.GOOS != "linux" {
		fmt.Printf("[restore backend] simulation: rollback %s -> %s\n", snap.SnapshotDir, snap.Subvol)
		return nil
	}

	tmpDir := snap.Subvol + ".restore-tmp"

	cmd := exec.Command("btrfs", "subvolume", "snapshot", snap.SnapshotDir, tmpDir)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("restore: create writable snapshot: %s: %w", strings.TrimSpace(string(out)), err)
	}

	if err := os.Rename(snap.Subvol, snap.Subvol+".old"); err != nil {
		exec.Command("btrfs", "subvolume", "delete", tmpDir).Run()
		return fmt.Errorf("restore: rename original: %w", err)
	}

	if err := os.Rename(tmpDir, snap.Subvol); err != nil {
		os.Rename(snap.Subvol+".old", snap.Subvol)
		exec.Command("btrfs", "subvolume", "delete", tmpDir).Run()
		return fmt.Errorf("restore: rename snapshot: %w", err)
	}

	exec.Command("btrfs", "subvolume", "delete", snap.Subvol+".old").Run()

	return nil
}

func (m *Manager) Delete(id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	snap, err := m.findSnapshotLocked(id)
	if err != nil {
		return err
	}
	m.remapPaths(snap)

	if m.simulate || runtime.GOOS != "linux" {
		fmt.Printf("[restore backend] simulation: btrfs subvolume delete %s\n", snap.SnapshotDir)
	} else {
		cmd := exec.Command("btrfs", "subvolume", "delete", snap.SnapshotDir)
		out, err := cmd.CombinedOutput()
		if err != nil {
			return fmt.Errorf("restore: delete snapshot: %s: %w", strings.TrimSpace(string(out)), err)
		}
	}

	if err := m.removeMeta(id); err != nil {
		return fmt.Errorf("restore: remove metadata: %w", err)
	}

	return nil
}

func (m *Manager) saveMeta(snap *Snapshot) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	metas, err := m.loadMetasLocked()
	if err != nil {
		metas = nil
	}

	metas = append(metas, *snap)
	return m.writeMetas(metas)
}

func (m *Manager) removeMeta(id string) error {
	metas, err := m.loadMetasLocked()
	if err != nil {
		return nil
	}

	var updated []Snapshot
	for _, s := range metas {
		if s.ID != id {
			updated = append(updated, s)
		}
	}
	return m.writeMetas(updated)
}

func (m *Manager) findSnapshot(id string) (*Snapshot, error) {
	metas, err := m.loadMetas()
	if err != nil {
		return nil, err
	}
	return findInMetas(metas, id)
}

func (m *Manager) findSnapshotLocked(id string) (*Snapshot, error) {
	metas, err := m.loadMetasLocked()
	if err != nil {
		return nil, err
	}
	return findInMetas(metas, id)
}

func findInMetas(metas []Snapshot, id string) (*Snapshot, error) {
	for _, s := range metas {
		if s.ID == id {
			return &s, nil
		}
	}
	return nil, fmt.Errorf("restore: snapshot %s not found", id)
}

// remapPaths applies the root prefix to a snapshot's recorded paths.
// Metadata files are never rewritten — remapping is in-memory only.
func (m *Manager) remapPaths(s *Snapshot) {
	if m.rootPrefix == "" {
		return
	}
	s.Subvol = m.rootPrefix + s.Subvol
	s.SnapshotDir = m.rootPrefix + s.SnapshotDir
}

func (m *Manager) loadMetas() ([]Snapshot, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.loadMetasLocked()
}

func (m *Manager) loadMetasLocked() ([]Snapshot, error) {
	data, err := os.ReadFile(m.metaPath)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("restore: read metadata: %w", err)
	}

	var snaps []Snapshot
	if err := json.Unmarshal(data, &snaps); err != nil {
		return nil, fmt.Errorf("restore: parse metadata: %w", err)
	}
	return snaps, nil
}

func (m *Manager) writeMetas(snaps []Snapshot) error {
	if snaps == nil {
		snaps = []Snapshot{}
	}

	if err := os.MkdirAll(filepath.Dir(m.metaPath), 0750); err != nil {
		return fmt.Errorf("restore: create metadata dir: %w", err)
	}

	data, err := json.MarshalIndent(snaps, "", "  ")
	if err != nil {
		return fmt.Errorf("restore: marshal metadata: %w", err)
	}

	if err := os.WriteFile(m.metaPath, data, 0640); err != nil {
		return fmt.Errorf("restore: write metadata: %w", err)
	}
	return nil
}
