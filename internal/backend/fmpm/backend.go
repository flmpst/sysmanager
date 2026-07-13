package fmpm

import (
	"fmt"
	"math"
	"os"
	"runtime"
	"sort"
	"strings"
	"unicode/utf8"

	fmpmapi "fmpm-core/api"
	"codeberg.org/flmp/sysmanager/libsyscore/log"
	"codeberg.org/flmp/sysmanager/libsyscore/state"
	"codeberg.org/flmp/sysmanager/libsyscore/transaction"
)

const backendName = "fmpm"

type Backend struct {
	simulate bool
	backup   map[string]state.PackageState
	fmpm     *fmpmapi.Manager
}

func New() *Backend {
	b := &Backend{
		simulate: os.Getenv("SYSMGR_SIMULATE_FMPM") == "1",
		backup:   make(map[string]state.PackageState),
	}
	if !b.simulate {
		mgr, err := fmpmapi.Open("")
		if err == nil {
			b.fmpm = mgr
		}
	}
	return b
}

func NewSimulated() *Backend {
	return &Backend{
		simulate: true,
		backup:   make(map[string]state.PackageState),
	}
}

func (b *Backend) Name() string {
	return backendName
}

func (b *Backend) CanHandle(act transaction.Action) bool {
	return act.Type == transaction.ActionInstall || act.Type == transaction.ActionRemove
}

func (b *Backend) Validate(act transaction.Action, current *state.SystemState) error {
	switch act.Type {
	case transaction.ActionInstall, transaction.ActionRemove:
		if act.Target == "" {
			return fmt.Errorf("fmpm: package name is empty")
		}
		return nil
	default:
		return fmt.Errorf("fmpm: unsupported action type %s", act.Type)
	}
}

func isKnown(name string, known []string) bool {
	for _, k := range known {
		if name == k {
			return true
		}
	}
	return false
}

func (b *Backend) Plan(current *state.SystemState, act transaction.Action) (*state.SystemState, error) {
	switch act.Type {
	case transaction.ActionInstall:
		return b.planInstall(current, act)
	case transaction.ActionRemove:
		return b.planRemove(current, act)
	default:
		return nil, fmt.Errorf("fmpm: unsupported action type %s", act.Type)
	}
}

func (b *Backend) Apply(current *state.SystemState, act transaction.Action) (*state.SystemState, error) {
	switch act.Type {
	case transaction.ActionInstall:
		return b.install(current, act)
	case transaction.ActionRemove:
		return b.remove(current, act)
	default:
		return nil, fmt.Errorf("fmpm: unsupported action type %s", act.Type)
	}
}

func (b *Backend) Revert(current *state.SystemState, act transaction.Action) (*state.SystemState, error) {
	switch act.Type {
	case transaction.ActionInstall:
		return b.remove(current, act)
	case transaction.ActionRemove:
		return b.install(current, act)
	default:
		return nil, fmt.Errorf("fmpm: unsupported action type %s", act.Type)
	}
}

func (b *Backend) planInstall(current *state.SystemState, act transaction.Action) (*state.SystemState, error) {
	name := act.Target
	next := copyState(current)
	if next.Packages == nil {
		next.Packages = make(map[string]state.PackageState)
	}

	if orig, ok := b.backup[name]; ok {
		next.Packages[name] = orig
		return next, nil
	}

	version := act.Params["version"]
	if version == "" {
		version = "1.0"
	}
	arch := act.Params["arch"]
	if arch == "" {
		arch = "amd64"
	}
	source := state.PackageSource(act.Params["source"])
	if source == "" {
		source = state.SourceOfficial
	}

	next.Packages[name] = state.PackageState{
		Name:    name,
		Version: version,
		Arch:    arch,
		Source:  source,
	}
	return next, nil
}

func (b *Backend) planRemove(current *state.SystemState, act transaction.Action) (*state.SystemState, error) {
	name := act.Target
	if _, exists := current.Packages[name]; !exists {
		return nil, fmt.Errorf("fmpm: package %s is not installed", name)
	}
	next := copyState(current)
	delete(next.Packages, name)
	return next, nil
}

func (b *Backend) install(current *state.SystemState, act transaction.Action) (*state.SystemState, error) {
	name := act.Target

	_ = b.backup // backup map is used in planInstall via the backup check

	if b.fmpm != nil && !b.simulate && runtime.GOOS == "linux" {
		if err := b.fmpm.Install(name); err != nil {
			return nil, fmt.Errorf("fmpm install: %w", err)
		}
	}

	next, err := b.planInstall(current, act)
	if err != nil {
		return nil, err
	}

	var pkg state.PackageState
	if orig, ok := b.backup[name]; ok {
		delete(b.backup, name)
		pkg = orig
		log.Info("package reinstalled", "name", name, "version", pkg.Version, "arch", pkg.Arch, "source", pkg.Source, "mode", map[bool]string{true: "simulate", false: "real"}[b.simulate])
	} else {
		pkg = next.Packages[name]
		log.Info("package installed", "name", name, "version", pkg.Version, "arch", pkg.Arch, "source", pkg.Source, "mode", map[bool]string{true: "simulate", false: "real"}[b.simulate])
	}

	return next, nil
}

func (b *Backend) remove(current *state.SystemState, act transaction.Action) (*state.SystemState, error) {
	name := act.Target

	pkg, exists := current.Packages[name]
	if !exists {
		return nil, fmt.Errorf("fmpm: package %s is not installed", name)
	}

	b.backup[name] = pkg

	if b.fmpm != nil && !b.simulate && runtime.GOOS == "linux" {
		if err := b.fmpm.Remove(name); err != nil {
			delete(b.backup, name)
			return nil, fmt.Errorf("fmpm remove: %w", err)
		}
	}

	next, err := b.planRemove(current, act)
	if err != nil {
		delete(b.backup, name)
		return nil, err
	}

	log.Info("package removed", "name", name, "version", pkg.Version, "mode", map[bool]string{true: "simulate", false: "real"}[b.simulate])
	return next, nil
}

var commonPackages = []string{
	"firefox", "thunderbird", "chromium", "brave", "librewolf",
	"vim", "neovim", "emacs", "nano", "helix",
	"curl", "wget", "git", "mercurial", "subversion",
	"openssh", "openssl", "ca-certificates",
	"systemd", "udev", "dbus", "polkit",
	"pipewire", "pulseaudio", "alsa-utils",
	"NetworkManager", "dhcpcd", "systemd-resolved",
	"linux", "linux-firmware", "linux-headers",
	"gcc", "clang", "make", "cmake", "python3", "go", "rust",
	"nginx", "apache2", "lighttpd",
	"mariadb", "postgresql", "sqlite",
	"docker", "podman", "containerd",
	"flatpak", "snapd", "snap",
	"sudo", "doas", "wheel",
	"bash", "zsh", "fish", "dash",
	"htop", "btop", "iftop", "iotop",
	"neofetch", "fastfetch", "screenfetch",
	"tmux", "screen", "byobu",
}

type RepoPkgInfo struct {
	Name        string `json:"name"`
	Version     string `json:"version"`
	Architecture string `json:"architecture"`
	Description string `json:"description"`
	Repository  string `json:"repository"`
}

func (b *Backend) PackageInfo(name string) (*RepoPkgInfo, error) {
	if name == "" {
		return nil, fmt.Errorf("fmpm: package name is empty")
	}
	if b.fmpm != nil {
		pkgs, err := b.fmpm.DB().SearchPackages(name)
		if err != nil {
			return nil, err
		}
		for _, p := range pkgs {
			if p.Name == name {
				return &RepoPkgInfo{
					Name:         p.Name,
					Version:      p.Version,
					Architecture: p.Architecture,
					Description:  p.Description,
					Repository:   p.Repository,
				}, nil
			}
		}
	}
	// fallback: check commonPackages
	for _, cn := range commonPackages {
		if cn == name {
			return &RepoPkgInfo{
				Name:        name,
				Version:     "—",
				Description: "common package",
				Repository:  "main",
			}, nil
		}
	}
	return nil, fmt.Errorf("fmpm: package %s not found", name)
}

func (b *Backend) SearchPackages(query string) ([]RepoPkgInfo, error) {
	if query == "" {
		return nil, nil
	}
	if b.fmpm != nil {
		pkgs, err := b.fmpm.DB().SearchPackages(query)
		if err != nil {
			return nil, err
		}
		result := make([]RepoPkgInfo, 0, len(pkgs))
		for _, p := range pkgs {
			result = append(result, RepoPkgInfo{
				Name:         p.Name,
				Version:      p.Version,
				Architecture: p.Architecture,
				Description:  p.Description,
				Repository:   p.Repository,
			})
		}
		return result, nil
	}

	// sim mode: filter commonPackages
	queryLower := strings.ToLower(query)
	var result []RepoPkgInfo
	for _, name := range commonPackages {
		if strings.Contains(strings.ToLower(name), queryLower) {
			result = append(result, RepoPkgInfo{
				Name:        name,
				Version:     "—",
				Description: "common package (simulated)",
				Repository:  "main",
			})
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

	// exact match — no suggestion needed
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
		result = append(result, Suggestion{
			Name:  c.name,
			Score: math.Round(score*100) / 100,
		})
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

	// baseline: common packages
	for _, p := range commonPackages {
		seen[p] = true
	}

	// real mode: merge with repo packages
	if b.fmpm != nil {
		pkgs, err := b.fmpm.DB().SearchPackages("")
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

func levenshtein(a, b string) int {
	if a == b {
		return 0
	}
	la, lb := utf8.RuneCountInString(a), utf8.RuneCountInString(b)
	if la == 0 {
		return lb
	}
	if lb == 0 {
		return la
	}
	if la > lb {
		a, b = b, a
		la, lb = lb, la
	}
	row := make([]int, la+1)
	for i := range row {
		row[i] = i
	}
	for i := 1; i <= lb; i++ {
		prev := i
		for j := 1; j <= la; j++ {
			cost := 1
			if rune(a[j-1]) == rune(b[i-1]) {
				cost = 0
			}
			val := min(row[j]+1, min(prev+1, row[j-1]+cost))
			row[j-1] = prev
			prev = val
		}
		row[la] = prev
	}
	return row[la]
}

func copyState(s *state.SystemState) *state.SystemState {
	next := state.NewSystemState()
	if s == nil {
		return next
	}
	for k, v := range s.Packages {
		next.Packages[k] = v
	}
	for k, v := range s.Configs {
		next.Configs[k] = v
	}
	for k, v := range s.Services {
		next.Services[k] = v
	}
	next.Boot = s.Boot
	next.Hardware = s.Hardware
	next.CapturedAt = s.CapturedAt
	return next
}
