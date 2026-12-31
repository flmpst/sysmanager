package main

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/flmpst/sysmanager/libsyscore/restore"
	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
)

type fmpmOfflinePlan struct {
	CreatedAt int64  `json:"created_at"`
	MaxImpact string `json:"max_impact"`
	Packages  []struct {
		ArchivePath string `json:"archive_path"`
		SHA256      string `json:"sha256"`
		Name        string `json:"name"`
		Arch        string `json:"arch"`
		Version     string `json:"version"`
	} `json:"packages"`
}

func readFMPMOfflinePlan(root string) *fmpmOfflinePlan {
	planPath := filepath.Join(root, "var", "lib", "fmpm", "offline-plan.json")
	raw, err := os.ReadFile(planPath)
	if err != nil {
		return nil
	}
	var plan fmpmOfflinePlan
	if err := json.Unmarshal(raw, &plan); err != nil || len(plan.Packages) == 0 {
		return nil
	}
	return &plan
}

// applyOfflineUpdate runs the full @sre offline update workflow:
// 1. Take a pre-update Btrfs snapshot (when snapDir is available)
// 2. Run static `fmpm --root <root> apply-offline` (with chroot fallback)
// 3. On failure, offer automatic rollback to the pre-update snapshot
func (s *sre) applyOfflineUpdate() {
	plan := readFMPMOfflinePlan(s.root)
	if plan == nil {
		s.setStatus("[yellow]no pending FMPM offline update plan found")
		return
	}

	tv := tview.NewTextView().SetDynamicColors(true)
	tv.SetBorder(true).SetTitle(" Apply FMPM v2 Offline Update (@sre) ")
	tv.SetDoneFunc(func(key tcell.Key) {
		if key == tcell.KeyEscape {
			s.showMain()
		}
	})
	layout := tview.NewFlex().SetDirection(tview.FlexRow).
		AddItem(s.status, 3, 0, false).
		AddItem(tv, 0, 1, true)
	s.pages.AddPage("offline-update", layout, true, true)
	s.pages.SwitchToPage("offline-update")

	var b strings.Builder
	fmt.Fprintf(&b, "[green]Staged FMPM v2 Offline Update[white] (%d package(s), impact=%s)\n", len(plan.Packages), plan.MaxImpact)
	for _, p := range plan.Packages {
		fmt.Fprintf(&b, "  • %s:%s -> %s\n", p.Name, p.Arch, p.Version)
	}
	b.WriteString("\n")
	tv.SetText(b.String())
	s.app.ForceDraw()

	// Step 1: Pre-update Btrfs snapshot
	var snapID string
	var mgr *restore.Manager
	if s.snapDir != "" {
		b.WriteString("[yellow]Step 1/2: Creating pre-update Btrfs snapshot...[white]\n")
		tv.SetText(b.String())
		s.app.ForceDraw()

		mgr = restore.NewRecoveryManager(s.snapDir)
		mgr.SetRootPrefix(s.root)
		snap, err := mgr.CreateAuto("/", fmt.Sprintf("sre: pre-offline-update (%d pkgs)", len(plan.Packages)))
		if err != nil {
			fmt.Fprintf(&b, "[red]  snapshot failed: %v (aborting offline update for safety)[white]\n", err)
			b.WriteString("\n(press Esc to go back)")
			tv.SetText(b.String())
			return
		}
		snapID = snap.ID
		fmt.Fprintf(&b, "[green]  snapshot created: %s[white]\n\n", snapID)
		tv.SetText(b.String())
		s.app.ForceDraw()
	}

	// Step 2: Execute static `fmpm --root <s.root> apply-offline`
	b.WriteString("[yellow]Step 2/2: Running fmpm --root " + s.root + " apply-offline...[white]\n")
	tv.SetText(b.String())
	s.app.ForceDraw()

	var cmd *exec.Cmd
	if _, err := exec.LookPath("fmpm"); err == nil {
		cmd = exec.Command("fmpm", "--root", s.root, "apply-offline")
	} else {
		cmd = exec.Command("chroot", s.root, "fmpm", "apply-offline")
	}
	out, err := cmd.CombinedOutput()
	if strings.TrimSpace(string(out)) != "" {
		fmt.Fprintf(&b, "  %s\n", strings.ReplaceAll(strings.TrimSpace(string(out)), "\n", "\n  "))
	}

	if err != nil {
		fmt.Fprintf(&b, "\n[red]Offline update failed: %v[white]\n", err)
		if snapID != "" && mgr != nil {
			fmt.Fprintf(&b, "[yellow]Rolling back to pre-update snapshot %s...[white]\n", snapID)
			tv.SetText(b.String())
			s.app.ForceDraw()
			if rbErr := mgr.Rollback(snapID); rbErr != nil {
				fmt.Fprintf(&b, "[red]Rollback failed: %v[white]\n", rbErr)
			} else {
				b.WriteString("[green]System cleanly rolled back to pre-update snapshot.[white]\n")
			}
		}
		b.WriteString("\n(press Esc to go back)")
		tv.SetText(b.String())
		return
	}

	b.WriteString("\n[green]Offline update applied cleanly! You can now reboot into your updated system.[white]\n")
	b.WriteString("(press Esc to return to menu and select Reboot)")
	tv.SetText(b.String())
	s.setStatus("[green]FMPM offline update complete — ready to reboot")
}

// runHeadlessOfflineUpdate handles `sre --apply-offline` invoked by init-sre
// when the kernel command line contains `sre.offline`.
// It scans partitions for a staged /var/lib/fmpm/offline-plan.json, takes a
// pre-update Btrfs snapshot when available, applies the offline update via
// `fmpm --root <mnt> apply-offline`, and rolls back automatically on failure.
func runHeadlessOfflineUpdate() error {
	parts := scanPartitions()
	if len(parts) == 0 {
		return fmt.Errorf("no block partitions detected via blkid")
	}

	for _, p := range parts {
		switch p.fs {
		case "", "swap", "vfat", "iso9660", "squashfs", "crypto_LUKS":
			continue
		}

		_ = os.MkdirAll(mountPoint, 0755)
		_ = syscall.Unmount(mountPoint, 0)
		if err := syscall.Mount(p.dev, mountPoint, p.fs, 0, ""); err != nil {
			continue
		}

		plan := readFMPMOfflinePlan(mountPoint)
		if plan == nil {
			_ = syscall.Unmount(mountPoint, 0)
			continue
		}

		fmt.Printf("sre: found staged FMPM v2 offline update on %s (%d package(s), impact=%s)\n",
			p.dev, len(plan.Packages), plan.MaxImpact)

		var snapID string
		var mgr *restore.Manager
		if snapDir := findSnapshotsDir(mountPoint); snapDir != "" {
			fmt.Printf("sre: creating pre-update Btrfs snapshot in %s...\n", snapDir)
			mgr = restore.NewRecoveryManager(snapDir)
			mgr.SetRootPrefix(mountPoint)
			snap, err := mgr.CreateAuto("/", fmt.Sprintf("sre: pre-offline-update (%d pkgs)", len(plan.Packages)))
			if err != nil {
				_ = syscall.Unmount(mountPoint, 0)
				return fmt.Errorf("pre-update snapshot failed: %w", err)
			}
			snapID = snap.ID
			fmt.Printf("sre: snapshot created: %s\n", snapID)
		}

		var cmd *exec.Cmd
		if _, err := exec.LookPath("fmpm"); err == nil {
			cmd = exec.Command("fmpm", "--root", mountPoint, "apply-offline")
		} else {
			cmd = exec.Command("chroot", mountPoint, "fmpm", "apply-offline")
		}
		out, err := cmd.CombinedOutput()
		if len(out) > 0 {
			fmt.Print(string(out))
		}

		if err != nil {
			if snapID != "" && mgr != nil {
				fmt.Fprintf(os.Stderr, "sre: offline update failed (%v); rolling back to %s...\n", err, snapID)
				if rbErr := mgr.Rollback(snapID); rbErr != nil {
					fmt.Fprintf(os.Stderr, "sre: rollback failed: %v\n", rbErr)
				} else {
					fmt.Fprintf(os.Stderr, "sre: rolled back cleanly to %s\n", snapID)
				}
			}
			syscall.Sync()
			_ = syscall.Unmount(mountPoint, 0)
			return fmt.Errorf("fmpm apply-offline failed: %w", err)
		}

		syscall.Sync()
		_ = syscall.Unmount(mountPoint, 0)
		fmt.Println("sre: offline update applied cleanly")
		return nil
	}

	return fmt.Errorf("no partition with a pending /var/lib/fmpm/offline-plan.json found")
}
