package fmpm

import (
	"encoding/json"

	"github.com/flmpst/sysmanager/libsyscore/state"
)

func jsonUnmarshal(data []byte, v any) error {
	return json.Unmarshal(data, v)
}

var commonPackages = []string{
	"bash", "coreutils", "curl", "diffutils", "findutils",
	"gawk", "git", "grep", "gzip", "less",
	"linux-firmware", "man-db", "nano", "openssh", "pacman",
	"procps-ng", "sed", "sudo", "systemd", "tar",
	"util-linux", "vim", "wget", "which", "zstd",
}

func copyState(s *state.SystemState) *state.SystemState {
	if s == nil {
		s = state.NewSystemState()
	}
	cp := *s
	if cp.Services != nil {
		cp.Services = make(map[string]state.ServiceState, len(s.Services))
		for k, v := range s.Services {
			cp.Services[k] = v
		}
	}
	if cp.Packages != nil {
		cp.Packages = make(map[string]state.PackageState, len(s.Packages))
		for k, v := range s.Packages {
			cp.Packages[k] = v
		}
	}
	if cp.Configs != nil {
		cp.Configs = make(map[string]state.ConfigFileState, len(s.Configs))
		for k, v := range s.Configs {
			cp.Configs[k] = v
		}
	}
	return &cp
}

func levenshtein(a, b string) int {
	la, lb := len(a), len(b)
	if la == 0 {
		return lb
	}
	if lb == 0 {
		return la
	}

	prev := make([]int, lb+1)
	curr := make([]int, lb+1)
	for j := 0; j <= lb; j++ {
		prev[j] = j
	}
	for i := 1; i <= la; i++ {
		curr[0] = i
		for j := 1; j <= lb; j++ {
			cost := 1
			if a[i-1] == b[j-1] {
				cost = 0
			}
			curr[j] = min(curr[j-1]+1, prev[j]+1, prev[j-1]+cost)
		}
		prev, curr = curr, prev
	}
	return prev[lb]
}

func min(first int, rest ...int) int {
	m := first
	for _, v := range rest {
		if v < m {
			m = v
		}
	}
	return m
}
