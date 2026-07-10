package state

import "encoding/json"

type DiffType string

const (
	DiffAdded   DiffType = "added"
	DiffRemoved DiffType = "removed"
	DiffChanged DiffType = "changed"
)

type DiffEntry struct {
	Type      DiffType `json:"type"`
	Component string   `json:"component"`
	Key       string   `json:"key"`
	Before    any      `json:"before,omitempty"`
	After     any      `json:"after,omitempty"`
}

type Diff struct {
	Entries []DiffEntry `json:"entries"`
}

func (a *SystemState) Diff(b *SystemState) *Diff {
	var d Diff

	seen := make(map[string]bool)

	for k, pkg := range b.Packages {
		seen[k] = true
		if old, ok := a.Packages[k]; !ok {
			d.Entries = append(d.Entries, DiffEntry{Type: DiffAdded, Component: "packages", Key: k, After: pkg})
		} else if old != pkg {
			d.Entries = append(d.Entries, DiffEntry{Type: DiffChanged, Component: "packages", Key: k, Before: old, After: pkg})
		}
	}
	for k, pkg := range a.Packages {
		if !seen[k] {
			d.Entries = append(d.Entries, DiffEntry{Type: DiffRemoved, Component: "packages", Key: k, Before: pkg})
		}
	}

	seen = make(map[string]bool)
	for k, cfg := range b.Configs {
		seen[k] = true
		if old, ok := a.Configs[k]; !ok {
			d.Entries = append(d.Entries, DiffEntry{Type: DiffAdded, Component: "configs", Key: k, After: cfg})
		} else if old.Checksum != cfg.Checksum {
			d.Entries = append(d.Entries, DiffEntry{Type: DiffChanged, Component: "configs", Key: k, Before: old, After: cfg})
		}
	}
	for k, cfg := range a.Configs {
		if !seen[k] {
			d.Entries = append(d.Entries, DiffEntry{Type: DiffRemoved, Component: "configs", Key: k, Before: cfg})
		}
	}

	seen = make(map[string]bool)
	for k, svc := range b.Services {
		seen[k] = true
		if old, ok := a.Services[k]; !ok {
			d.Entries = append(d.Entries, DiffEntry{Type: DiffAdded, Component: "services", Key: k, After: svc})
		} else if old != svc {
			d.Entries = append(d.Entries, DiffEntry{Type: DiffChanged, Component: "services", Key: k, Before: old, After: svc})
		}
	}
	for k, svc := range a.Services {
		if !seen[k] {
			d.Entries = append(d.Entries, DiffEntry{Type: DiffRemoved, Component: "services", Key: k, Before: svc})
		}
	}

	return &d
}

func (d *Diff) JSON() string {
	b, _ := json.MarshalIndent(d, "", "  ")
	return string(b)
}

func (d *Diff) HasChanges() bool {
	return len(d.Entries) > 0
}
