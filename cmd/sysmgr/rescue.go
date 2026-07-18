package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
)

// installRescueEntry adds a systemd-boot loader entry that boots the same
// kernel/initrd as the newest existing entry but into rescue.target.
// Conservative: systemd-boot only, never touches the default entry.
func installRescueEntry() error {
	entriesDir, err := findLoaderEntries()
	if err != nil {
		return err
	}

	entries, err := filepath.Glob(filepath.Join(entriesDir, "*.conf"))
	if err != nil || len(entries) == 0 {
		return fmt.Errorf("no loader entries found in %s", entriesDir)
	}
	sort.Strings(entries)

	// clone the newest entry that is not ours
	var src string
	for i := len(entries) - 1; i >= 0; i-- {
		if !strings.Contains(filepath.Base(entries[i]), "sysmanager-rescue") {
			src = entries[i]
			break
		}
	}
	if src == "" {
		return fmt.Errorf("no suitable source entry found in %s", entriesDir)
	}

	data, err := os.ReadFile(src)
	if err != nil {
		return fmt.Errorf("read %s: %w", src, err)
	}

	var out []string
	hasOptions := false
	for _, line := range strings.Split(string(data), "\n") {
		if strings.HasPrefix(line, "title") {
			out = append(out, "title    SysManager Rescue (rescue.target)")
			continue
		}
		if strings.HasPrefix(line, "options") {
			out = append(out, line+" systemd.unit=rescue.target")
			hasOptions = true
			continue
		}
		out = append(out, line)
	}
	if !hasOptions {
		return fmt.Errorf("source entry %s has no options line; cannot build rescue entry", src)
	}

	dst := filepath.Join(entriesDir, "sysmanager-rescue.conf")
	content := strings.Join(out, "\n")
	if !strings.HasSuffix(content, "\n") {
		content += "\n"
	}
	if err := os.WriteFile(dst, []byte(content), 0644); err != nil {
		return fmt.Errorf("write %s: %w", dst, err)
	}
	fmt.Printf("rescue entry installed: %s (cloned from %s)\n", dst, filepath.Base(src))

	// Dedicated SRE initramfs entry (independent of the main initramfs)
	if err := installSREEntry(entriesDir, string(data)); err != nil {
		fmt.Printf("note: SRE entry skipped: %v\n", err)
	}
	// Recovery rootfs entry (@sre btrfs subvolume, built by tools/mksre-rootfs)
	if err := installRootfsEntry(entriesDir, string(data)); err != nil {
		fmt.Printf("note: rootfs entry skipped: %v\n", err)
	}
	fmt.Println("select the SysManager entry at the boot menu when needed")
	return nil
}

// installRootfsEntry writes a boot entry that boots the @sre recovery
// subvolume (Qt GUI + TUI, full userland). Skipped when no btrfs subvolume
// named @sre exists on the root device.
func installRootfsEntry(entriesDir, srcData string) error {
	const subvol = "@sre"
	if !subvolExists(subvol) {
		return fmt.Errorf("btrfs subvolume %s not found (build it with tools/mksre-rootfs)", subvol)
	}

	var out []string
	hasRootflags := false
	for _, line := range strings.Split(srcData, "\n") {
		switch {
		case strings.HasPrefix(line, "title"):
			out = append(out, "title    SysManager Recovery (rootfs GUI)")
		case strings.HasPrefix(line, "options"):
			fields := strings.Fields(line)
			var kept []string
			for _, f := range fields {
				if strings.HasPrefix(f, "rootflags=") {
					rf := strings.TrimPrefix(f, "rootflags=")
					var parts []string
					for _, p := range strings.Split(rf, ",") {
						if !strings.HasPrefix(p, "subvol=") {
							parts = append(parts, p)
						}
					}
					parts = append(parts, "subvol="+subvol)
					f = "rootflags=" + strings.Join(parts, ",")
					hasRootflags = true
				}
				kept = append(kept, f)
			}
			if !hasRootflags {
				kept = append(kept, "rootflags=subvol="+subvol)
			}
			out = append(out, strings.Join(kept, " "))
		default:
			out = append(out, line)
		}
	}
	dst := filepath.Join(entriesDir, "sysmanager-recovery-rootfs.conf")
	content := strings.Join(out, "\n")
	if !strings.HasSuffix(content, "\n") {
		content += "\n"
	}
	if err := os.WriteFile(dst, []byte(content), 0644); err != nil {
		return fmt.Errorf("write %s: %w", dst, err)
	}
	fmt.Printf("recovery rootfs entry installed: %s\n", dst)
	return nil
}

// subvolExists checks for a btrfs subvolume by listing the toplevel.
func subvolExists(name string) bool {
	out, err := exec.Command("btrfs", "subvolume", "list", "/").CombinedOutput()
	if err != nil {
		return false
	}
	for _, line := range strings.Split(string(out), "\n") {
		if strings.HasSuffix(line, " "+name) || strings.HasSuffix(line, "/"+name) {
			return true
		}
	}
	return false
}

// installSREEntry writes a boot entry pointing at the dedicated SRE
// initramfs (initramfs-sre.img) when that image exists next to the
// source entry's initrd.
func installSREEntry(entriesDir, srcData string) error {
	var initrdLine string
	for _, line := range strings.Split(srcData, "\n") {
		if strings.HasPrefix(line, "initrd") {
			initrdLine = line
			break
		}
	}
	if initrdLine == "" {
		return fmt.Errorf("source entry has no initrd line")
	}
	fields := strings.Fields(initrdLine)
	if len(fields) < 2 {
		return fmt.Errorf("malformed initrd line: %q", initrdLine)
	}
	initrdPath := fields[len(fields)-1]
	sreImg := filepath.Join(filepath.Dir(initrdPath), "initramfs-sre.img")

	// the loader paths are ESP-relative; check the file on the ESP itself
	espRoot := filepath.Dir(filepath.Dir(entriesDir))
	if _, err := os.Stat(filepath.Join(espRoot, sreImg)); err != nil {
		return fmt.Errorf("%s not found (build it first, see docs/sre.md)", sreImg)
	}

	var out []string
	for _, line := range strings.Split(srcData, "\n") {
		switch {
		case strings.HasPrefix(line, "title"):
			out = append(out, "title    SysManager Recovery Environment (SRE)")
		case strings.HasPrefix(line, "initrd"):
			out = append(out, "initrd  "+sreImg)
		default:
			out = append(out, line)
		}
	}
	dst := filepath.Join(entriesDir, "sysmanager-sre.conf")
	content := strings.Join(out, "\n")
	if !strings.HasSuffix(content, "\n") {
		content += "\n"
	}
	if err := os.WriteFile(dst, []byte(content), 0644); err != nil {
		return fmt.Errorf("write %s: %w", dst, err)
	}
	fmt.Printf("SRE entry installed: %s\n", dst)
	return nil
}

func findLoaderEntries() (string, error) {
	candidates := []string{
		"/boot/loader/entries",
		"/efi/loader/entries",
		"/boot/efi/loader/entries",
	}
	for _, dir := range candidates {
		if st, err := os.Stat(dir); err == nil && st.IsDir() {
			return dir, nil
		}
	}
	return "", fmt.Errorf("systemd-boot entries directory not found (looked in %s) — only systemd-boot is supported",
		strings.Join(candidates, ", "))
}
