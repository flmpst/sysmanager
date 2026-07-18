package packagekit

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"sort"
	"strings"
	"unicode/utf8"

	"codeberg.org/flmp/sysmanager/libsyscore/log"
	"codeberg.org/flmp/sysmanager/libsyscore/state"
	"codeberg.org/flmp/sysmanager/libsyscore/transaction"
)

const backendName = "packagekit"

type Backend struct {
	simulate bool
	backup   map[string]state.PackageState
}

func New() *Backend {
	return &Backend{
		simulate: os.Getenv("SYSMGR_SIMULATE_PACKAGEKIT") == "1",
		backup:   make(map[string]state.PackageState),
	}
}

func NewSimulated() *Backend {
	return &Backend{
		simulate: true,
		backup:   make(map[string]state.PackageState),
	}
}

func (b *Backend) Name() string { return backendName }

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
		return nil, fmt.Errorf("packagekit: unsupported action type %s", act.Type)
	}
}

func (b *Backend) pkInstall(name string) error {
	if b.simulate {
		log.Info("packagekit install", "name", name, "mode", "simulate")
		return nil
	}
	return installPackage(name)
}

func (b *Backend) pkRemove(name string) error {
	if b.simulate {
		log.Info("packagekit remove", "name", name, "mode", "simulate")
		return nil
	}
	return removePackage(name)
}

type RepoPkgInfo struct {
	Name         string `json:"name"`
	Version      string `json:"version"`
	Architecture string `json:"architecture,omitempty"`
	Description  string `json:"description,omitempty"`
	Repository   string `json:"repository,omitempty"`
}

func (b *Backend) SearchPackages(query string) ([]RepoPkgInfo, error) {
	if query == "" {
		return nil, nil
	}
	if !b.simulate {
		pkgs, err := searchPackages(query)
		if err == nil {
			return pkgs, nil
		}
		log.Warn("packagekit search failed", "err", err)
	}
	queryLower := strings.ToLower(query)
	var result []RepoPkgInfo
	for _, name := range commonPackages {
		if strings.Contains(strings.ToLower(name), queryLower) {
			result = append(result, RepoPkgInfo{
				Name: name, Version: "—", Description: "common package (simulated)",
			})
		}
	}
	if result == nil {
		result = []RepoPkgInfo{}
	}
	return result, nil
}

func (b *Backend) PackageInfo(name string) (*RepoPkgInfo, error) {
	if name == "" {
		return nil, fmt.Errorf("packagekit: package name is empty")
	}
	if !b.simulate {
		info, err := packageInfo(name)
		if err == nil {
			return info, nil
		}
		log.Warn("packagekit info failed", "name", name, "err", err)
	}
	for _, cn := range commonPackages {
		if cn == name {
			return &RepoPkgInfo{Name: name, Version: "—", Description: "common package"}, nil
		}
	}
	return nil, fmt.Errorf("packagekit: package %s not found", name)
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
		maxLen := max(maxInputLen, utf8.RuneCountInString(c.name))
		score := 1.0 - float64(c.dist)/float64(maxLen)
		result = append(result, Suggestion{Name: c.name, Score: math.Round(score*100) / 100})
	}
	return result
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
	if !b.simulate {
		pkgs, err := searchPackages("")
		if err == nil {
			for _, p := range pkgs {
				seen[p.Name] = true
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
	buf, _ := json.Marshal([]any{})
	return string(buf), nil
}

func (b *Backend) RepoAdd(name, url string, priority int) error {
	return fmt.Errorf("packagekit: repo management not supported")
}

func (b *Backend) RepoRemove(name string) error {
	return fmt.Errorf("packagekit: repo management not supported")
}

// PackageDetails combines repo metadata, PK GetDetails, and owned files.
type PackageDetails struct {
	RepoPkgInfo
	License string   `json:"license,omitempty"`
	Group   string   `json:"group,omitempty"`
	URL     string   `json:"url,omitempty"`
	Size    uint64   `json:"size,omitempty"`
	Files   []string `json:"files,omitempty"`
}

// PackageDetails resolves the package and enriches it with PK details and
// the owned-file list (file list only for installed packages).
func (b *Backend) PackageDetails(name string) (*PackageDetails, error) {
	info, err := b.PackageInfo(name)
	if err != nil {
		return nil, err
	}
	out := &PackageDetails{RepoPkgInfo: *info}
	if b.simulate {
		out.License = "GPL-3.0"
		out.Group = "system"
		return out, nil
	}
	pkgs, err := resolveTx("Resolve", "", []string{name}, uint32(0))
	if err != nil || len(pkgs) == 0 {
		return out, nil
	}
	pkgID := pkgs[0].PackageID
	if d, err := getDetails(pkgID); err == nil {
		out.License = d.License
		out.Group = d.Group
		out.URL = d.URL
		out.Size = d.Size
		if d.Detail != "" {
			out.Description = d.Detail
		}
	}
	if files, err := getFiles(pkgID); err == nil {
		out.Files = files
	}
	return out, nil
}

func (b *Backend) RepoSync() error {
	if b.simulate {
		return nil
	}
	return syncRepos()
}

// UpdateInfo describes one pending update.
type UpdateInfo struct {
	Name     string `json:"name"`
	Version  string `json:"version"`
	Arch     string `json:"arch,omitempty"`
	Severity string `json:"severity"`
	Category string `json:"category"`
	Summary  string `json:"summary,omitempty"`
}

// GetUpdates lists pending updates categorized as security/kernel/normal.
func (b *Backend) GetUpdates() ([]UpdateInfo, error) {
	if b.simulate {
		return []UpdateInfo{
			{Name: "openssl", Version: "3.2.1-2", Severity: "security", Category: "security", Summary: "TLS library security fix"},
			{Name: "linux", Version: "6.9.3-1", Severity: "normal", Category: "kernel", Summary: "Linux kernel"},
		}, nil
	}
	entries, err := getUpdates()
	if err != nil {
		return nil, err
	}
	out := make([]UpdateInfo, 0, len(entries))
	for _, e := range entries {
		out = append(out, UpdateInfo(e))
	}
	return out, nil
}
