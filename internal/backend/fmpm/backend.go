package fmpm

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"unicode/utf8"

	"codeberg.org/flmp/sysmanager/libsyscore/log"
	"codeberg.org/flmp/sysmanager/libsyscore/state"
	"codeberg.org/flmp/sysmanager/libsyscore/transaction"
)

const backendName = "fmpm"

type simRepo struct {
	Name     string `json:"name"`
	URL      string `json:"url"`
	Priority int    `json:"priority"`
}

// OfflinePlanSummary mirrors FMPM v2's /var/lib/fmpm/offline-plan.json.
type OfflinePlanSummary struct {
	CreatedAt int64 `json:"created_at"`
	MaxImpact string `json:"max_impact"`
	Packages  []struct {
		ArchivePath string `json:"archive_path"`
		SHA256      string `json:"sha256"`
		Name        string `json:"name"`
		Arch        string `json:"arch"`
		Version     string `json:"version"`
	} `json:"packages"`
}

// Backend is a 100% pure-Go (zero-CGO) backend for FMPM v2.
// It reads FMPM v2's SQLite WAL database (fmpm.db) directly and delegates
// transactional mutations to the static `fmpm` v2 binary.
type Backend struct {
	simulate bool
	rootDir  string // e.g. "/var/lib/fmpm"
	cacheDir string // e.g. "/var/cache/fmpm"
	sysRoot  string // e.g. "/"
	fmpmBin  string
	db       *sql.DB
	backup   map[string]state.PackageState
	simRepos []simRepo
}

func New(root, cache string) (*Backend, error) {
	b := &Backend{
		simulate: os.Getenv("SYSMGR_SIMULATE_FMPM") == "1",
		rootDir:  root,
		cacheDir: cache,
		sysRoot:  "/",
		fmpmBin:  "fmpm",
		backup:   make(map[string]state.PackageState),
		simRepos: []simRepo{},
	}
	if envBin := os.Getenv("FMPM_BIN"); envBin != "" {
		b.fmpmBin = envBin
	}
	if !b.simulate {
		dbPath := filepath.Join(root, "fmpm.db")
		// Graceful fallback for legacy v1 installations still using packages.db
		if _, err := os.Stat(dbPath); os.IsNotExist(err) {
			legacy := filepath.Join(root, "packages.db")
			if _, err2 := os.Stat(legacy); err2 == nil {
				dbPath = legacy
			}
		}
		if err := os.MkdirAll(root, 0755); err != nil {
			return nil, fmt.Errorf("fmpm: mkdir %s: %w", root, err)
		}
		conn, err := sql.Open(sqliteDriverName, dbPath+"?_journal_mode=WAL&_busy_timeout=5000")
		if err != nil {
			return nil, fmt.Errorf("fmpm: open db %s: %w", dbPath, err)
		}
		b.db = conn
		b.ensureReposTable()
	}
	return b, nil
}

func (b *Backend) ensureReposTable() {
	if b.db == nil {
		return
	}
	if _, err := b.db.Exec(`CREATE TABLE IF NOT EXISTS repositories (
		name            TEXT PRIMARY KEY,
		url             TEXT NOT NULL,
		priority        INTEGER NOT NULL DEFAULT 50,
		enabled         INTEGER NOT NULL DEFAULT 1,
		gpg_fingerprint TEXT NOT NULL DEFAULT '',
		last_sync       INTEGER NOT NULL DEFAULT 0,
		last_serial     INTEGER NOT NULL DEFAULT 0,
		last_etag       TEXT NOT NULL DEFAULT ''
	)`); err != nil {
		log.Warn("fmpm: ensure repositories table", "err", err)
	}
}

func NewSimulated() *Backend {
	return &Backend{
		simulate: true,
		rootDir:  "/var/lib/fmpm",
		cacheDir: "/var/cache/fmpm",
		sysRoot:  "/",
		fmpmBin:  "fmpm",
		backup:   make(map[string]state.PackageState),
		simRepos: []simRepo{},
	}
}

func (b *Backend) Name() string { return backendName }

func (b *Backend) Close() {
	if b.db != nil {
		_ = b.db.Close()
		b.db = nil
	}
}

func (b *Backend) CanHandle(act transaction.Action) bool {
	return act.Type == transaction.ActionInstall || act.Type == transaction.ActionRemove
}

func (b *Backend) NewAction(act transaction.Action) (transaction.ActionHandler, error) {
	switch act.Type {
	case transaction.ActionInstall:
		return &installAction{
			BaseAction: transaction.BaseAction{ActType: act.Type, ActTarget: act.Target, Params: act.Params},
			b:          b,
		}, nil
	case transaction.ActionRemove:
		return &removeAction{
			BaseAction: transaction.BaseAction{ActType: act.Type, ActTarget: act.Target, Params: act.Params},
			b:          b,
		}, nil
	default:
		return nil, fmt.Errorf("fmpm: unsupported action type %s", act.Type)
	}
}

// HasPendingOfflineUpdate checks /var/lib/fmpm/offline-plan.json staged for @sre.
func (b *Backend) HasPendingOfflineUpdate() (*OfflinePlanSummary, error) {
	planPath := filepath.Join(b.rootDir, "offline-plan.json")
	raw, err := os.ReadFile(planPath)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var plan OfflinePlanSummary
	if err := json.Unmarshal(raw, &plan); err != nil {
		return nil, fmt.Errorf("parse offline-plan.json: %w", err)
	}
	return &plan, nil
}

// HasInterruptedJournal reports whether /var/lib/fmpm/journal.json exists after a crash.
func (b *Backend) HasInterruptedJournal() bool {
	_, err := os.Stat(filepath.Join(b.rootDir, "journal.json"))
	return err == nil
}

// NeedsReboot reports whether FMPM v2 flagged /run/fmpm/reboot-required.
func (b *Backend) NeedsReboot() bool {
	_, err := os.Stat(filepath.Join(b.sysRoot, "run", "fmpm", "reboot-required"))
	return err == nil
}

// ScheduleSREOfflineUpdate sets a one-shot boot entry into @sre so the staged offline plan
// is applied cleanly on the next reboot.
func (b *Backend) ScheduleSREOfflineUpdate() error {
	if _, err := exec.LookPath("bootctl"); err == nil {
		out, err := exec.Command("bootctl", "set-oneshot", "sre.conf").CombinedOutput()
		if err == nil {
			return nil
		}
		log.Warn("fmpm: bootctl set-oneshot failed, trying grub-editenv", "out", string(out), "err", err)
	}
	if _, err := exec.LookPath("grub-editenv"); err == nil {
		out, err := exec.Command("grub-editenv", "/boot/grub/grubenv", "set", "next_entry=FlmpLinux SRE (Offline Update)").CombinedOutput()
		if err != nil {
			return fmt.Errorf("grub-editenv failed: %s: %w", strings.TrimSpace(string(out)), err)
		}
		return nil
	}
	return fmt.Errorf("neither bootctl nor grub-editenv found to schedule @sre oneshot boot")
}

func (b *Backend) runFMPM(args ...string) error {
	cmd := exec.Command(b.fmpmBin, args...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("fmpm %s failed: %s (%w)", strings.Join(args, " "), strings.TrimSpace(string(out)), err)
	}
	return nil
}

func (b *Backend) cgoInstall(name string) error {
	if b.simulate {
		return nil
	}
	return b.runFMPM("in", name)
}

func (b *Backend) cgoRemove(name string) error {
	if b.simulate {
		return nil
	}
	return b.runFMPM("rm", name)
}

func (b *Backend) cgoSync() error {
	if b.simulate {
		return nil
	}
	return b.runFMPM("update")
}

type RepoPkgInfo struct {
	Name         string `json:"name"`
	Version      string `json:"version"`
	Architecture string `json:"architecture"`
	Description  string `json:"description"`
	Repository   string `json:"repository"`
	Impact       string `json:"impact,omitempty"`
}

func (b *Backend) PackageInfo(name string) (*RepoPkgInfo, error) {
	if name == "" {
		return nil, fmt.Errorf("fmpm: package name is empty")
	}
	if b.db != nil && !b.simulate {
		var p RepoPkgInfo
		var metaJSON string
		err := b.db.QueryRow(`
			SELECT name, version, arch, repo, meta_json
			FROM repo_packages WHERE name = ? ORDER BY version DESC LIMIT 1
		`, name).Scan(&p.Name, &p.Version, &p.Architecture, &p.Repository, &metaJSON)
		if err == nil {
			var meta struct {
				Description string `json:"description"`
				Impact      string `json:"impact"`
			}
			_ = json.Unmarshal([]byte(metaJSON), &meta)
			p.Description = meta.Description
			p.Impact = meta.Impact
			return &p, nil
		}
	}
	for _, cn := range commonPackages {
		if cn == name {
			return &RepoPkgInfo{Name: name, Version: "—", Description: "common package", Repository: "core"}, nil
		}
	}
	return nil, fmt.Errorf("fmpm: package %s not found", name)
}

func (b *Backend) SearchPackages(query string) ([]RepoPkgInfo, error) {
	if query == "" {
		return nil, nil
	}
	if b.db != nil && !b.simulate {
		rows, err := b.db.Query(`
			SELECT name, version, arch, repo, meta_json
			FROM repo_packages
			WHERE lower(name) LIKE ? OR lower(meta_json) LIKE ?
			ORDER BY name, version DESC LIMIT 50
		`, "%"+strings.ToLower(query)+"%", "%"+strings.ToLower(query)+"%")
		if err == nil {
			defer rows.Close()
			var result []RepoPkgInfo
			for rows.Next() {
				var p RepoPkgInfo
				var metaJSON string
				if err := rows.Scan(&p.Name, &p.Version, &p.Architecture, &p.Repository, &metaJSON); err == nil {
					var meta struct {
						Description string `json:"description"`
						Impact      string `json:"impact"`
					}
					_ = json.Unmarshal([]byte(metaJSON), &meta)
					p.Description = meta.Description
					p.Impact = meta.Impact
					result = append(result, p)
				}
			}
			if len(result) > 0 {
				return result, nil
			}
		}
	}
	queryLower := strings.ToLower(query)
	var result []RepoPkgInfo
	for _, name := range commonPackages {
		if strings.Contains(strings.ToLower(name), queryLower) {
			result = append(result, RepoPkgInfo{Name: name, Version: "—", Description: "common package (simulated)", Repository: "core"})
		}
	}
	if result == nil {
		result = []RepoPkgInfo{}
	}
	return result, nil
}

type Suggestion struct {
	Name  string  `json:"name"`
	Score float64 `json:"score"`
}

func (b *Backend) SuggestPackages(input string) []Suggestion {
	if input == "" {
		return nil
	}
	known := b.getAllKnownPackages()
	for _, k := range known {
		if input == k {
			return nil
		}
	}
	type candidate struct {
		name string
		dist int
	}
	var candidates []candidate
	for _, k := range known {
		d := levenshtein(input, k)
		if d <= 2 || strings.HasPrefix(k, input) || strings.HasPrefix(input, k) {
			candidates = append(candidates, candidate{k, d})
		}
	}
	if len(candidates) == 0 {
		return nil
	}
	sort.Slice(candidates, func(i, j int) bool {
		return candidates[i].dist < candidates[j].dist
	})
	limit := 5
	if len(candidates) < limit {
		limit = len(candidates)
	}
	result := make([]Suggestion, 0, limit)
	maxInputLen := utf8.RuneCountInString(input)
	for _, c := range candidates[:limit] {
		maxLen := maxInt(maxInputLen, utf8.RuneCountInString(c.name))
		score := 1.0 - float64(c.dist)/float64(maxLen)
		result = append(result, Suggestion{Name: c.name, Score: math.Round(score*100) / 100})
	}
	return result
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func (b *Backend) IsKnown(name string) bool {
	for _, k := range b.getAllKnownPackages() {
		if name == k {
			return true
		}
	}
	return false
}

func (b *Backend) getAllKnownPackages() []string {
	seen := make(map[string]bool)
	for _, p := range commonPackages {
		seen[p] = true
	}
	if b.db != nil && !b.simulate {
		rows, err := b.db.Query(`SELECT DISTINCT name FROM repo_packages`)
		if err == nil {
			defer rows.Close()
			for rows.Next() {
				var name string
				if rows.Scan(&name) == nil {
					seen[name] = true
				}
			}
		}
	}
	result := make([]string, 0, len(seen))
	for name := range seen {
		result = append(result, name)
	}
	return result
}

func (b *Backend) RepoList() (string, error) {
	if b.simulate || b.db == nil {
		buf, err := json.Marshal(b.simRepos)
		if err != nil {
			return "[]", nil
		}
		return string(buf), nil
	}
	rows, err := b.db.Query(`SELECT name, url, priority FROM repositories WHERE enabled = 1 ORDER BY priority DESC, name`)
	if err != nil {
		return "[]", err
	}
	defer rows.Close()
	repos := []simRepo{}
	for rows.Next() {
		var r simRepo
		if err := rows.Scan(&r.Name, &r.URL, &r.Priority); err == nil {
			repos = append(repos, r)
		}
	}
	buf, _ := json.Marshal(repos)
	return string(buf), nil
}

func (b *Backend) RepoAdd(name, url string, priority int) error {
	if priority <= 0 {
		priority = 50
	}
	if b.simulate || b.db == nil {
		for _, r := range b.simRepos {
			if r.Name == name {
				return fmt.Errorf("repo %s already exists", name)
			}
		}
		b.simRepos = append(b.simRepos, simRepo{Name: name, URL: url, Priority: priority})
		return nil
	}
	_, err := b.db.Exec(`
		INSERT INTO repositories(name, url, priority, enabled) VALUES(?, ?, ?, 1)
		ON CONFLICT(name) DO UPDATE SET url=excluded.url, priority=excluded.priority, enabled=1
	`, name, url, priority)
	return err
}

func (b *Backend) RepoRemove(name string) error {
	if b.simulate || b.db == nil {
		for i, r := range b.simRepos {
			if r.Name == name {
				b.simRepos = append(b.simRepos[:i], b.simRepos[i+1:]...)
				return nil
			}
		}
		return fmt.Errorf("repo %s not found", name)
	}
	res, err := b.db.Exec(`DELETE FROM repositories WHERE name = ?`, name)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return fmt.Errorf("repo %s not found", name)
	}
	return nil
}

func (b *Backend) RepoSync() error {
	return b.cgoSync()
}
