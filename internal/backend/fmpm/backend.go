package fmpm

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"os/exec"
	"sort"
	"strings"
	"unicode/utf8"

	fmpmv2 "github.com/flmpst/fmpm/pkg/fmpm"
	"github.com/flmpst/sysmanager/libsyscore/log"
	"github.com/flmpst/sysmanager/libsyscore/state"
	"github.com/flmpst/sysmanager/libsyscore/transaction"
)

const backendName = "fmpm"

type simRepo struct {
	Name     string `json:"name"`
	URL      string `json:"url"`
	Priority int    `json:"priority"`
}

// Backend integrates sysmanager with FMPM v2 strictly through its public Go SDK (github.com/flmpst/fmpm/pkg/fmpm).
// Zero CGO, zero direct access to fmpm.db.
type Backend struct {
	simulate bool
	client   *fmpmv2.Client
	fmpmBin  string
	backup        map[string]state.PackageState
	simRepos      []simRepo
	stagedOffline bool
}

// New opens an FMPM v2 client rooted at sysRoot (pass "/" for the live system).
func New(sysRoot, _ string) (*Backend, error) {
	if sysRoot == "" || sysRoot == "/var/lib/fmpm" {
		sysRoot = "/"
	}
	b := &Backend{
		simulate: os.Getenv("SYSMGR_SIMULATE_FMPM") == "1",
		fmpmBin:  "fmpm",
		backup:   make(map[string]state.PackageState),
		simRepos: []simRepo{},
	}
	if envBin := os.Getenv("FMPM_BIN"); envBin != "" {
		b.fmpmBin = envBin
	}
	if !b.simulate {
		cli, err := fmpmv2.Open(sysRoot)
		if err != nil {
			return nil, fmt.Errorf("fmpm: open client (%s): %w", sysRoot, err)
		}
		b.client = cli
	}
	return b, nil
}

func NewSimulated() *Backend {
	return &Backend{
		simulate: true,
		fmpmBin:  "fmpm",
		backup:   make(map[string]state.PackageState),
		simRepos: []simRepo{},
	}
}

func (b *Backend) Name() string { return backendName }

func (b *Backend) Close() {
	if b.client != nil {
		_ = b.client.Close()
		b.client = nil
	}
}

func (b *Backend) CanHandle(act transaction.Action) bool {
	return act.Type == transaction.ActionInstall || act.Type == transaction.ActionRemove || act.Type == transaction.ActionUpgrade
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
	case transaction.ActionUpgrade:
		return &upgradeAction{
			BaseAction: transaction.BaseAction{ActType: act.Type, ActTarget: act.Target, Params: act.Params},
			b:          b,
		}, nil
	default:
		return nil, fmt.Errorf("fmpm: unsupported action type %s", act.Type)
	}
}

func (b *Backend) HasPendingOfflineUpdate() (*fmpmv2.OfflinePlan, error) {
	if b.simulate || b.client == nil {
		return nil, nil
	}
	return b.client.PendingOfflineUpdate()
}

func (b *Backend) HasInterruptedJournal() bool {
	if b.simulate || b.client == nil {
		return false
	}
	return b.client.HasInterruptedJournal()
}

func (b *Backend) NeedsReboot() bool {
	if b.simulate || b.client == nil {
		return false
	}
	return b.client.NeedsReboot()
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
	return b.runFMPM("install", "-y", name)
}

func (b *Backend) cgoRemove(name string) error {
	if b.simulate {
		return nil
	}
	return b.runFMPM("remove", "-y", name)
}

func (b *Backend) cgoSync() error {
	if b.simulate || b.client == nil {
		return nil
	}
	return b.client.SyncAllRepos()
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
	if b.client != nil && !b.simulate {
		if p, err := b.client.PackageInfo(name); err == nil {
			return &RepoPkgInfo{
				Name:         p.Name,
				Version:      p.Version,
				Architecture: p.Architecture,
				Description:  p.Description,
				Repository:   p.Repository,
				Impact:       p.Impact,
			}, nil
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
	if b.client != nil && !b.simulate {
		if pkgs, err := b.client.SearchPackages(query); err == nil && len(pkgs) > 0 {
			result := make([]RepoPkgInfo, 0, len(pkgs))
			for _, p := range pkgs {
				result = append(result, RepoPkgInfo{
					Name:         p.Name,
					Version:      p.Version,
					Architecture: p.Architecture,
					Description:  p.Description,
					Repository:   p.Repository,
					Impact:       p.Impact,
				})
			}
			return result, nil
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
	if b.client != nil && !b.simulate {
		if names, err := b.client.ListKnownPackageNames(); err == nil {
			for _, n := range names {
				seen[n] = true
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
	if b.simulate || b.client == nil {
		buf, err := json.Marshal(b.simRepos)
		if err != nil {
			return "[]", nil
		}
		return string(buf), nil
	}
	repos, err := b.client.RepoList()
	if err != nil {
		return "[]", err
	}
	buf, _ := json.Marshal(repos)
	return string(buf), nil
}

func (b *Backend) RepoAdd(name, url string, priority int) error {
	if priority <= 0 {
		priority = 50
	}
	if b.simulate || b.client == nil {
		for _, r := range b.simRepos {
			if r.Name == name {
				return fmt.Errorf("repo %s already exists", name)
			}
		}
		b.simRepos = append(b.simRepos, simRepo{Name: name, URL: url, Priority: priority})
		return nil
	}
	return b.client.RepoAdd(name, url, priority)
}

func (b *Backend) RepoRemove(name string) error {
	if b.simulate || b.client == nil {
		for i, r := range b.simRepos {
			if r.Name == name {
				b.simRepos = append(b.simRepos[:i], b.simRepos[i+1:]...)
				return nil
			}
		}
		return fmt.Errorf("repo %s not found", name)
	}
	return b.client.RepoRemove(name)
}

func (b *Backend) RepoSync() error {
	return b.cgoSync()
}

// RefreshState synchronizes SystemState.Packages with the live FMPM v2 database
// using composite `name:arch` keys so CLI fmpm changes never cause split-brain.
func (b *Backend) RefreshState(current *state.SystemState) error {
	if b.simulate || b.client == nil || current == nil {
		return nil
	}
	installed, err := b.client.ListInstalled()
	if err != nil {
		return err
	}
	fresh := make(map[string]state.PackageState, len(installed))
	for _, p := range installed {
		arch := normalizeArch(p.Arch)
		key := pkgKey(p.Name, arch)
		fresh[key] = state.PackageState{
			Name:      p.Name,
			Version:   fmt.Sprintf("%s-%d", p.Version, p.Release),
			Arch:      arch,
			Source:    state.SourceOfficial,
			Essential: p.Essential,
		}
	}
	current.Packages = fresh
	return nil
}

// ConsumeStagedOffline returns true if the last Apply staged an @sre offline update.
func (b *Backend) ConsumeStagedOffline() bool {
	v := b.stagedOffline
	b.stagedOffline = false
	return v
}

func (b *Backend) cgoUpgrade(name string) error {
	if b.simulate {
		return nil
	}
	if name == "" || name == "*" {
		return b.runFMPM("upgrade", "-y")
	}
	return b.runFMPM("upgrade", "-y", name)
}
