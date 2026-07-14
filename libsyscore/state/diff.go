package state

import (
	"encoding/json"
	"fmt"
	"strings"
)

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
	Field     string   `json:"field,omitempty"`
	Before    any      `json:"before,omitempty"`
	After     any      `json:"after,omitempty"`
	Body      string   `json:"body,omitempty"`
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
		} else {
			if old.Version != pkg.Version {
				d.Entries = append(d.Entries, DiffEntry{Type: DiffChanged, Component: "packages", Key: k, Field: "version", Before: old.Version, After: pkg.Version, Body: fmt.Sprintf("- version: %s\n+ version: %s", old.Version, pkg.Version)})
			}
			if old.Arch != pkg.Arch {
				d.Entries = append(d.Entries, DiffEntry{Type: DiffChanged, Component: "packages", Key: k, Field: "arch", Before: old.Arch, After: pkg.Arch, Body: fmt.Sprintf("- arch: %s\n+ arch: %s", old.Arch, pkg.Arch)})
			}
			if old.Source != pkg.Source {
				d.Entries = append(d.Entries, DiffEntry{Type: DiffChanged, Component: "packages", Key: k, Field: "source", Before: old.Source, After: pkg.Source, Body: fmt.Sprintf("- source: %s\n+ source: %s", old.Source, pkg.Source)})
			}
			if old.Essential != pkg.Essential {
				d.Entries = append(d.Entries, DiffEntry{Type: DiffChanged, Component: "packages", Key: k, Field: "essential", Before: old.Essential, After: pkg.Essential, Body: fmt.Sprintf("- essential: %t\n+ essential: %t", old.Essential, pkg.Essential)})
			}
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
			body := computeUnifiedDiff("", string(cfg.Content))
			d.Entries = append(d.Entries, DiffEntry{Type: DiffAdded, Component: "configs", Key: k, After: cfg, Body: body})
		} else if old.Checksum != cfg.Checksum {
			body := computeUnifiedDiff(string(old.Content), string(cfg.Content))
			d.Entries = append(d.Entries, DiffEntry{Type: DiffChanged, Component: "configs", Key: k, Field: "content", Body: body})
		}
	}
	for k, cfg := range a.Configs {
		if !seen[k] {
			body := computeUnifiedDiff(string(cfg.Content), "")
			d.Entries = append(d.Entries, DiffEntry{Type: DiffRemoved, Component: "configs", Key: k, Before: cfg, Body: body})
		}
	}

	seen = make(map[string]bool)
	for k, svc := range b.Services {
		seen[k] = true
		if old, ok := a.Services[k]; !ok {
			d.Entries = append(d.Entries, DiffEntry{Type: DiffAdded, Component: "services", Key: k, After: svc})
		} else {
			if old.Enabled != svc.Enabled {
				d.Entries = append(d.Entries, DiffEntry{Type: DiffChanged, Component: "services", Key: k, Field: "enabled", Before: old.Enabled, After: svc.Enabled, Body: fmt.Sprintf("- enabled: %t\n+ enabled: %t", old.Enabled, svc.Enabled)})
			}
			if old.Running != svc.Running {
				d.Entries = append(d.Entries, DiffEntry{Type: DiffChanged, Component: "services", Key: k, Field: "running", Before: old.Running, After: svc.Running, Body: fmt.Sprintf("- running: %t\n+ running: %t", old.Running, svc.Running)})
			}
			if old.Masked != svc.Masked {
				d.Entries = append(d.Entries, DiffEntry{Type: DiffChanged, Component: "services", Key: k, Field: "masked", Before: old.Masked, After: svc.Masked, Body: fmt.Sprintf("- masked: %t\n+ masked: %t", old.Masked, svc.Masked)})
			}
		}
	}
	for k, svc := range a.Services {
		if !seen[k] {
			d.Entries = append(d.Entries, DiffEntry{Type: DiffRemoved, Component: "services", Key: k, Before: svc})
		}
	}

	return &d
}

type diffEdit struct {
	op   byte
	text string
}

func computeUnifiedDiff(oldText, newText string) string {
	var oldLines, newLines []string
	if oldText != "" {
		oldLines = strings.Split(strings.TrimSuffix(oldText, "\n"), "\n")
	}
	if newText != "" {
		newLines = strings.Split(strings.TrimSuffix(newText, "\n"), "\n")
	}

	m, n := len(oldLines), len(newLines)
	dp := make([][]int, m+1)
	for i := range dp {
		dp[i] = make([]int, n+1)
	}
	for i := 1; i <= m; i++ {
		for j := 1; j <= n; j++ {
			if oldLines[i-1] == newLines[j-1] {
				dp[i][j] = dp[i-1][j-1] + 1
			} else if dp[i-1][j] >= dp[i][j-1] {
				dp[i][j] = dp[i-1][j]
			} else {
				dp[i][j] = dp[i][j-1]
			}
		}
	}

	var edits []diffEdit
	i, j := m, n
	for i > 0 || j > 0 {
		if i > 0 && j > 0 && oldLines[i-1] == newLines[j-1] {
			edits = append(edits, diffEdit{' ', oldLines[i-1]})
			i--
			j--
		} else if j > 0 && (i == 0 || dp[i][j-1] >= dp[i-1][j]) {
			edits = append(edits, diffEdit{'+', newLines[j-1]})
			j--
		} else {
			edits = append(edits, diffEdit{'-', oldLines[i-1]})
			i--
		}
	}
	for l, r := 0, len(edits)-1; l < r; l, r = l+1, r-1 {
		edits[l], edits[r] = edits[r], edits[l]
	}

	const ctx = 3
	var hunks [][]diffEdit
	var cur []diffEdit
	hasChange := false
	for _, e := range edits {
		if e.op == ' ' {
			if hasChange {
				cur = append(cur, e)
				tail := countTrailingContext(cur)
				if tail > ctx {
					cur = cur[:len(cur)-(tail-ctx)]
					hunks = append(hunks, cur)
					cur = nil
					hasChange = false
				}
			}
		} else {
			if !hasChange && len(cur) > ctx {
				cur = cur[len(cur)-ctx:]
			}
			hasChange = true
			cur = append(cur, e)
		}
	}
	if len(cur) > 0 {
		cur = trimTrailingContext(cur, ctx)
		hunks = append(hunks, cur)
	}

	var b strings.Builder
	oldLine, newLine := 1, 1
	for _, hunk := range hunks {
		oldStart, newStart := oldLine, newLine
		oldCount, newCount := 0, 0

		skip := countLeadingContext(hunk, ctx)

		oldLine += skip
		newLine += skip
		oldStart += skip
		newStart += skip
		relevant := hunk[skip:]

		for _, e := range relevant {
			switch e.op {
			case ' ':
				oldCount++
				newCount++
				oldLine++
				newLine++
			case '-':
				oldCount++
				oldLine++
			case '+':
				newCount++
				newLine++
			}
		}

		if oldCount == 0 {
			oldStart = 0
		}
		if newCount == 0 {
			newStart = 0
		}
		fmt.Fprintf(&b, "@@ -%d,%d +%d,%d @@\n", oldStart, oldCount, newStart, newCount)
		for _, e := range relevant {
			b.WriteByte(e.op)
			b.WriteString(e.text)
			b.WriteByte('\n')
		}
	}
	return b.String()
}

func countTrailingContext(edits []diffEdit) int {
	n := 0
	for i := len(edits) - 1; i >= 0 && edits[i].op == ' '; i-- {
		n++
	}
	return n
}

func countLeadingContext(edits []diffEdit, max int) int {
	n := 0
	for _, e := range edits {
		if e.op == ' ' && n < max {
			n++
		} else {
			break
		}
	}
	return n
}

func trimTrailingContext(edits []diffEdit, max int) []diffEdit {
	tail := countTrailingContext(edits)
	if tail > max {
		edits = edits[:len(edits)-(tail-max)]
	}
	head := countLeadingContext(edits, max*2)
	if head > max {
		edits = edits[head-max:]
	}
	return edits
}

func (d *Diff) JSON() string {
	b, _ := json.MarshalIndent(d, "", "  ")
	return string(b)
}

func (d *Diff) HasChanges() bool {
	return len(d.Entries) > 0
}
