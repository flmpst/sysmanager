// sysman-sre is the SysManager Recovery Environment: a self-contained,
// statically linked, mouse-capable TUI running inside a dedicated initramfs.
// It must NOT import daemon, dbus, auth, or fmpm (cgo) — only pure-Go
// packages so CGO_ENABLED=0 works.
package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
	"time"

	"github.com/flmpst/sysmanager/libsyscore/restore"
	"github.com/flmpst/sysmanager/libsyscore/transaction"
	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
)

const mountPoint = "/mnt"

type sre struct {
	app     *tview.Application
	pages   *tview.Pages
	root    string // mounted real system root ("" until mounted)
	snapDir string
	status  *tview.TextView
}

func main() {
	for _, arg := range os.Args[1:] {
		if arg == "--apply-offline" {
			if err := runHeadlessOfflineUpdate(); err != nil {
				fmt.Fprintf(os.Stderr, "sre --apply-offline: %v\n", err)
				os.Exit(1)
			}
			return
		}
	}

	s := &sre{}
	s.app = tview.NewApplication()
	s.pages = tview.NewPages()
	s.app.EnableMouse(true)

	s.status = tview.NewTextView().
		SetDynamicColors(true).
		SetTextAlign(tview.AlignCenter)
	s.status.SetBorder(true).SetTitle(" SysManager Recovery ")

	s.showMount()
	if err := s.app.SetRoot(s.pages, true).Run(); err != nil {
		fmt.Fprintf(os.Stderr, "sre: %v\n", err)
		os.Exit(1)
	}
}

func (s *sre) setStatus(msg string) {
	s.status.SetText(msg)
}

// --- mount screen ---

type partition struct {
	dev, size, fs, label string
}

func scanPartitions() []partition {
	out, err := exec.Command("blkid", "-o", "export").Output()
	if err != nil {
		return nil
	}
	var parts []partition
	var cur partition
	for _, line := range strings.Split(string(out), "\n") {
		line = strings.TrimSpace(line)
		switch {
		case strings.HasPrefix(line, "DEVNAME="):
			cur.dev = strings.TrimPrefix(line, "DEVNAME=")
		case strings.HasPrefix(line, "TYPE="):
			cur.fs = strings.TrimPrefix(line, "TYPE=")
		case strings.HasPrefix(line, "LABEL="):
			cur.label = strings.TrimPrefix(line, "LABEL=")
		case line == "" && cur.dev != "":
			if cur.fs != "" {
				parts = append(parts, cur)
			}
			cur = partition{}
		}
	}
	if cur.dev != "" && cur.fs != "" {
		parts = append(parts, cur)
	}
	sort.Slice(parts, func(i, j int) bool {
		if (parts[i].fs == "btrfs") != (parts[j].fs == "btrfs") {
			return parts[i].fs == "btrfs"
		}
		return parts[i].dev < parts[j].dev
	})
	return parts
}

func (s *sre) showMount() {
	parts := scanPartitions()

	list := tview.NewList().ShowSecondaryText(false)
	list.SetBorder(true).SetTitle(" Select system partition (btrfs required for snapshots) ")
	for _, p := range parts {
		label := fmt.Sprintf("%s  [%s] %s", p.dev, p.fs, p.label)
		p := p
		list.AddItem(label, "", 0, func() { s.mountPartition(p) })
	}
	list.AddItem("Rescan", "", 0, s.showMount)
	list.AddItem("Shell (manual mount)", "", 0, s.openShell)
	list.AddItem("Reboot", "", 0, s.reboot)

	frame := tview.NewFlex().
		AddItem(nil, 0, 1, false).
		AddItem(tview.NewFlex().SetDirection(tview.FlexRow).
			AddItem(nil, 0, 1, false).
			AddItem(list, 0, 3, true).
			AddItem(nil, 0, 1, false), 0, 2, true).
		AddItem(nil, 0, 1, false)
	s.pages.AddPage("mount", frame, true, true)
}

func (s *sre) mountPartition(p partition) {
	os.MkdirAll(mountPoint, 0755)
	syscall.Unmount(mountPoint, 0)

	fs := p.fs
	if fs == "" {
		fs = "auto"
	}
	if err := syscall.Mount(p.dev, mountPoint, fs, 0, ""); err != nil {
		s.setStatus(fmt.Sprintf("[red]mount %s failed: %v", p.dev, err))
		return
	}
	s.root = mountPoint
	s.snapDir = findSnapshotsDir(mountPoint)
	if s.snapDir == "" {
		s.setStatus(fmt.Sprintf("[yellow]%s mounted at %s — no snapshots found on it", p.dev, mountPoint))
	} else {
		s.setStatus(fmt.Sprintf("[green]%s mounted at %s — snapshots: %s", p.dev, mountPoint, s.snapDir))
	}
	s.showMain()
}

// findSnapshotsDir supports the flat layout sysmanager creates:
// <root>/.snapshots/snapshots.json
func findSnapshotsDir(root string) string {
	candidates := []string{
		filepath.Join(root, ".snapshots"),
	}
	if matches, _ := filepath.Glob(filepath.Join(root, "*", ".snapshots")); len(matches) > 0 {
		candidates = append(candidates, matches...)
	}
	for _, dir := range candidates {
		if _, err := os.Stat(filepath.Join(dir, "snapshots.json")); err == nil {
			return dir
		}
	}
	return ""
}

// --- main menu ---

// lastChangeSummary reads the journal and summarizes the most recent
// transaction — the "why am I here" context for recovery.
func (s *sre) lastChangeSummary() string {
	jPath := filepath.Join(s.root, "var", "lib", "sysmanager", "journal.db")
	j, err := transaction.NewJournal(jPath)
	if err != nil {
		return ""
	}
	defer j.Close()
	txs, err := j.List()
	if err != nil || len(txs) == 0 {
		return ""
	}
	tx := txs[0]
	var b strings.Builder
	fmt.Fprintf(&b, "last change: %s at %s", tx.Status, tx.CreatedAt.Format("2006-01-02 15:04"))
	if tx.Reason != "" {
		fmt.Fprintf(&b, " (%s)", tx.Reason)
	}
	b.WriteString(" — ")
	var installs, removals, configs, services int
	for _, a := range tx.Actions {
		switch a.Type {
		case transaction.ActionInstall:
			installs++
		case transaction.ActionRemove:
			removals++
		case transaction.ActionModifyConfig, transaction.ActionSemanticConfig:
			configs++
		default:
			services++
		}
	}
	var parts []string
	if installs > 0 {
		parts = append(parts, fmt.Sprintf("%d installed", installs))
	}
	if removals > 0 {
		parts = append(parts, fmt.Sprintf("%d removed", removals))
	}
	if configs > 0 {
		parts = append(parts, fmt.Sprintf("%d config changes", configs))
	}
	if services > 0 {
		parts = append(parts, fmt.Sprintf("%d service changes", services))
	}
	if len(parts) == 0 {
		parts = append(parts, "no actions")
	}
	b.WriteString(strings.Join(parts, ", "))
	return b.String()
}

func (s *sre) showMain() {
	list := tview.NewList().ShowSecondaryText(false)

	header := tview.NewTextView().SetDynamicColors(true)
	headerText := "[white]Recovery actions"
	if summary := s.lastChangeSummary(); summary != "" {
		headerText = "[yellow]" + summary + "[white]"
		if s.snapDir != "" {
			headerText += "\n[gray]tip: 'Roll back to a snapshot' restores the state before this change"
		}
	}
	header.SetText(headerText)
	header.SetBorder(true).SetTitle(" Why am I here ")

	list.SetBorder(true).SetTitle(" Recovery actions ")

	if plan := readFMPMOfflinePlan(s.root); plan != nil {
		headerText = fmt.Sprintf("[green]Pending FMPM v2 offline update: %d package(s) (impact=%s)[white]\n", len(plan.Packages), plan.MaxImpact) + headerText
		header.SetText(headerText)
		list.AddItem("Apply FMPM offline update", fmt.Sprintf("snapshot + fmpm --root apply-offline (%d pkgs)", len(plan.Packages)), 'u', s.applyOfflineUpdate)
	}
	if s.snapDir != "" {
		list.AddItem("Roll back to a snapshot", "btrfs snapshot restore — reverses system breakage", 'r', s.showSnapshots)
		list.AddItem("Create a safety snapshot", "snapshot the current (broken) state before repairing", 'c', s.createSafetySnapshot)
	}
	list.AddItem("View transactions", "journal of system changes (read-only)", 't', s.showTransactions)
	list.AddItem("Repair boot", "reinstall bootloader + regenerate initramfs", 'b', s.repairBoot)
	list.AddItem("Repair packages", "reinstall essential packages (best effort)", 'p', s.repairPackages)
	list.AddItem("Enable network (wired)", "DHCP on the first ethernet device", 'n', s.enableNetwork)
	list.AddItem("View logs", "errors from the previous boot", 'l', s.showLogs)
	list.AddItem("Shell", "open a root shell (busybox)", 's', s.openShell)
	list.AddItem("Reboot", "", 'q', s.reboot)

	layout := tview.NewFlex().SetDirection(tview.FlexRow).
		AddItem(s.status, 3, 0, false).
		AddItem(header, 4, 0, false).
		AddItem(list, 0, 1, true)
	s.pages.AddPage("main", layout, true, true)
	s.pages.SwitchToPage("main")
}

// createSafetySnapshot makes a manual snapshot of the current (broken)
// system before any repair attempt.
func (s *sre) createSafetySnapshot() {
	mgr := restore.NewRecoveryManager(s.snapDir)
	mgr.SetRootPrefix(s.root)
	snap, err := mgr.CreateAuto("/", "sre: pre-repair safety snapshot")
	if err != nil {
		s.setStatus(fmt.Sprintf("[red]snapshot failed: %v", err))
		return
	}
	s.setStatus(fmt.Sprintf("[green]safety snapshot created: %s", snap.ID))
}

// --- snapshot rollback ---

func (s *sre) showSnapshots() {
	mgr := restore.NewRecoveryManager(s.snapDir)
	mgr.SetRootPrefix(s.root)
	snaps, err := mgr.List()
	if err != nil || len(snaps) == 0 {
		s.setStatus("[yellow]no snapshots available")
		return
	}

	list := tview.NewList().ShowSecondaryText(false)
	title := " Select snapshot to restore "
	if free := mgr.FreeSpace(); free >= 0 {
		title = fmt.Sprintf(" Select snapshot (%.1f GiB free) ", float64(free)/float64(1<<30))
	}
	list.SetBorder(true).SetTitle(title)
	for _, sn := range snaps {
		sn := sn
		auto := ""
		if sn.Auto {
			auto = " (auto)"
		}
		label := fmt.Sprintf("%s%s — %s — %s", sn.ID, auto, sn.CreatedAt.Format("2006-01-02 15:04:05"), sn.Description)
		list.AddItem(label, "", 0, func() { s.confirmRollback(mgr, sn) })
	}
	list.AddItem("Back", "", 0, s.showMain)

	layout := tview.NewFlex().SetDirection(tview.FlexRow).
		AddItem(s.status, 3, 0, false).
		AddItem(list, 0, 1, true)
	s.pages.AddPage("snapshots", layout, true, true)
	s.pages.SwitchToPage("snapshots")
}

func (s *sre) confirmRollback(mgr *restore.Manager, snap restore.Snapshot) {
	modal := tview.NewModal().
		SetText(fmt.Sprintf("Roll back the system to\n\n%s (%s)?\n\nThe current system state will be replaced.\nA safety copy is kept as .old during the operation.", snap.ID, snap.CreatedAt.Format("2006-01-02 15:04:05"))).
		AddButtons([]string{"Roll back", "Cancel"}).
		SetDoneFunc(func(idx int, _ string) {
			if idx != 0 {
				s.pages.SwitchToPage("snapshots")
				return
			}
			s.setStatus("[yellow]rolling back...")
			s.app.ForceDraw()
			if err := mgr.Rollback(snap.ID); err != nil {
				s.setStatus(fmt.Sprintf("[red]rollback failed: %v", err))
			} else {
				s.setStatus("[green]rollback complete — reboot into the restored system")
			}
			s.showMain()
		})
	s.pages.AddPage("confirm", modal, true, true)
}

// --- transactions (read-only) ---

func (s *sre) showTransactions() {
	jPath := filepath.Join(s.root, "var", "lib", "sysmanager", "journal.db")
	j, err := transaction.NewJournal(jPath)
	if err != nil {
		s.setStatus(fmt.Sprintf("[red]open journal: %v", err))
		return
	}
	defer j.Close()
	txs, err := j.List()
	if err != nil {
		s.setStatus(fmt.Sprintf("[red]read journal: %v", err))
		return
	}

	tv := tview.NewTextView().SetDynamicColors(true)
	tv.SetBorder(true).SetTitle(" Transactions (newest first) — read-only ")
	var b strings.Builder
	if len(txs) == 0 {
		b.WriteString("  (no transactions)\n")
	}
	for _, tx := range txs {
		color := "green"
		switch tx.Status {
		case transaction.StatusFailed:
			color = "red"
		case transaction.StatusRolledBack:
			color = "yellow"
		case transaction.StatusCancelled:
			color = "gray"
		}
		fmt.Fprintf(&b, "[%s]%s  %s[white]\n", color, tx.ID, tx.Status)
		fmt.Fprintf(&b, "  %s", tx.CreatedAt.Format(time.RFC3339))
		if tx.Reason != "" {
			fmt.Fprintf(&b, "  reason: %s", tx.Reason)
		}
		b.WriteString("\n")
		for _, a := range tx.Actions {
			fmt.Fprintf(&b, "    • %s %s\n", a.Type, a.Target)
		}
		b.WriteString("\n")
	}
	tv.SetText(b.String())

	tv.SetDoneFunc(func(key tcell.Key) {
		if key == tcell.KeyEscape {
			s.showMain()
		}
	})
	layout := tview.NewFlex().SetDirection(tview.FlexRow).
		AddItem(s.status, 3, 0, false).
		AddItem(tv, 0, 1, true)
	s.pages.AddPage("txs", layout, true, true)
	s.pages.SwitchToPage("txs")
}

// --- repairs ---

func chrootRun(root, name string, args ...string) (string, error) {
	full := append([]string{root, name}, args...)
	cmd := exec.Command("chroot", full...)
	out, err := cmd.CombinedOutput()
	return strings.TrimSpace(string(out)), err
}

func (s *sre) runRepair(title string, steps [][]string) {
	tv := tview.NewTextView().SetDynamicColors(true)
	tv.SetBorder(true).SetTitle(" " + title + " ")
	tv.SetDoneFunc(func(key tcell.Key) {
		if key == tcell.KeyEscape {
			s.showMain()
		}
	})
	layout := tview.NewFlex().SetDirection(tview.FlexRow).
		AddItem(s.status, 3, 0, false).
		AddItem(tv, 0, 1, true)
	s.pages.AddPage("repair", layout, true, true)
	s.pages.SwitchToPage("repair")

	var b strings.Builder
	for _, step := range steps {
		fmt.Fprintf(&b, "[yellow]$ chroot %s %s[white]\n", s.root, strings.Join(step, " "))
		s.app.ForceDraw()
		out, err := chrootRun(s.root, step[0], step[1:]...)
		if out != "" {
			fmt.Fprintf(&b, "  %s\n", strings.ReplaceAll(out, "\n", "\n  "))
		}
		if err != nil {
			fmt.Fprintf(&b, "[red]  failed: %v[white]\n", err)
		} else {
			b.WriteString("[green]  ok[white]\n")
		}
		tv.SetText(b.String())
		s.app.ForceDraw()
	}
	b.WriteString("\n(press Esc to go back)")
	tv.SetText(b.String())
}

func (s *sre) repairBoot() {
	steps := [][]string{{"bootctl", "install"}}
	if _, err := os.Stat(filepath.Join(s.root, "usr", "bin", "mkinitcpio")); err == nil {
		steps = append(steps, []string{"mkinitcpio", "-P"})
	} else if _, err := os.Stat(filepath.Join(s.root, "usr", "bin", "dracut")); err == nil {
		steps = append(steps, []string{"dracut", "--regenerate-all", "--force"})
	}
	s.runRepair("Repair boot", steps)
}

func (s *sre) repairPackages() {
	var steps [][]string
	essentials := []string{"glibc", "systemd", "dbus"}
	if _, err := os.Stat(filepath.Join(s.root, "usr", "bin", "fmpm")); err == nil {
		for _, p := range essentials {
			steps = append(steps, []string{"fmpm", "reinstall", p})
		}
	} else if _, err := os.Stat(filepath.Join(s.root, "usr", "bin", "pacman")); err == nil {
		steps = append(steps, append([]string{"pacman", "-S", "--noconfirm"}, essentials...))
	} else if _, err := os.Stat(filepath.Join(s.root, "usr", "bin", "apt-get")); err == nil {
		for _, p := range essentials {
			steps = append(steps, []string{"apt-get", "install", "--reinstall", "-y", p})
		}
	} else {
		s.setStatus("[red]no supported package manager found on the system")
		return
	}
	s.runRepair("Repair packages (essential set)", steps)
}

// --- logs ---

func (s *sre) showLogs() {
	tv := tview.NewTextView().SetDynamicColors(true)
	tv.SetBorder(true).SetTitle(" Previous boot errors ")
	tv.SetDoneFunc(func(key tcell.Key) {
		if key == tcell.KeyEscape {
			s.showMain()
		}
	})

	var out string
	if _, err := exec.LookPath("journalctl"); err == nil {
		cmd := exec.Command("journalctl", "--root="+s.root, "-b", "-1", "-p", "err", "--no-pager", "-n", "100")
		if data, err := cmd.CombinedOutput(); err == nil && len(data) > 0 {
			out = string(data)
		}
	}
	if out == "" {
		var b strings.Builder
		for _, f := range []string{"/var/log/syslog", "/var/log/messages", "/var/log/dmesg"} {
			data, err := exec.Command("tail", "-n", "50", filepath.Join(s.root, f)).CombinedOutput()
			if err == nil && len(data) > 0 {
				fmt.Fprintf(&b, "[yellow]== %s ==[white]\n%s\n", f, data)
			}
		}
		if b.Len() == 0 {
			b.WriteString("no logs found (journald logs need journalctl in the initramfs)")
		}
		out = b.String()
	}
	tv.SetText(out)

	layout := tview.NewFlex().SetDirection(tview.FlexRow).
		AddItem(s.status, 3, 0, false).
		AddItem(tv, 0, 1, true)
	s.pages.AddPage("logs", layout, true, true)
	s.pages.SwitchToPage("logs")
}

// --- network ---

// enableNetwork runs DHCP on the first non-loopback ethernet device.
// Package repair needs network access; wifi is out of scope in the SRE.
func (s *sre) enableNetwork() {
	ifaces, err := filepath.Glob("/sys/class/net/e*")
	if err != nil || len(ifaces) == 0 {
		s.setStatus("[red]no ethernet device found")
		return
	}
	iface := filepath.Base(ifaces[0])
	s.setStatus(fmt.Sprintf("[yellow]requesting DHCP on %s...", iface))
	s.app.ForceDraw()

	dhcp := ""
	for _, c := range []string{"udhcpc", "dhcpcd", "dhclient"} {
		if _, err := exec.LookPath(c); err == nil {
			dhcp = c
			break
		}
	}
	if dhcp == "" {
		s.setStatus("[red]no DHCP client available (udhcpc/dhcpcd/dhclient)")
		return
	}
	var cmd *exec.Cmd
	switch dhcp {
	case "udhcpc":
		cmd = exec.Command("udhcpc", "-i", iface, "-q", "-n")
	case "dhcpcd":
		cmd = exec.Command("dhcpcd", iface)
	case "dhclient":
		cmd = exec.Command("dhclient", iface)
	}
	out, err := cmd.CombinedOutput()
	if err != nil {
		s.setStatus(fmt.Sprintf("[red]DHCP on %s failed: %v (%s)", iface, err, strings.TrimSpace(string(out))))
		return
	}
	s.setStatus(fmt.Sprintf("[green]network up on %s", iface))
}

// --- shell & power ---

func (s *sre) openShell() {
	s.app.Suspend(func() {
		shell := os.Getenv("SHELL")
		if shell == "" {
			shell = "/bin/sh"
		}
		cmd := exec.Command(shell)
		cmd.Stdin = os.Stdin
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
		cmd.Env = append(os.Environ(), "PS1=sre:\\w# ")
		cmd.Run()
	})
}

func (s *sre) reboot() {
	modal := tview.NewModal().
		SetText("Reboot now?").
		AddButtons([]string{"Reboot", "Cancel"}).
		SetDoneFunc(func(idx int, _ string) {
			if idx == 0 {
				syscall.Sync()
				if s.root != "" {
					syscall.Unmount(s.root, 0)
				}
				syscall.Reboot(syscall.LINUX_REBOOT_CMD_RESTART)
			} else {
				s.pages.SwitchToPage("main")
			}
		})
	s.pages.AddPage("reboot", modal, true, true)
}
