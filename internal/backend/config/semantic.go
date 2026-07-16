package config

import (
	"crypto/sha256"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"codeberg.org/flmp/sysmanager/libsyscore/log"
	"codeberg.org/flmp/sysmanager/libsyscore/state"
	"codeberg.org/flmp/sysmanager/libsyscore/transaction"
)

type semanticAction struct {
	transaction.BaseAction
	b *Backend
}

func (a *semanticAction) Description() string {
	v := a.Params["verb"]
	if v == "" {
		return "semantic config"
	}
	return fmt.Sprintf("config %s %s", v, a.Target())
}

func (a *semanticAction) Validate(current *state.SystemState) error {
	verb := a.Params["verb"]
	switch verb {
	case "set_hostname", "set_timezone", "set_locale", "set_keymap", "set_ntp",
		"add_dns", "remove_dns", "add_hosts", "remove_hosts":
		return nil
	}
	return fmt.Errorf("config: unknown semantic verb %q", verb)
}

func (a *semanticAction) Plan(current *state.SystemState) (*state.SystemState, error) {
	next := copyState(current)
	if next.Configs == nil {
		next.Configs = make(map[string]state.ConfigFileState)
	}
	return a.planFiles(next)
}

func (a *semanticAction) planFiles(next *state.SystemState) (*state.SystemState, error) {
	switch a.Params["verb"] {
	case "set_hostname":
		return a.planHostname(next)
	case "set_timezone":
		return a.planTimezone(next)
	case "add_dns", "remove_dns":
		return a.planDNS(next)
	case "add_hosts", "remove_hosts":
		return a.planHosts(next)
	case "set_locale":
		return a.planLocale(next)
	case "set_keymap":
		return a.planKeymap(next)
	case "set_ntp":
		return a.planNTP(next)
	}
	return next, nil
}

func (a *semanticAction) Apply(current *state.SystemState) (*state.SystemState, error) {
	verb := a.Params["verb"]
	switch verb {
	case "set_hostname":
		return a.applyHostname(current)
	case "set_timezone":
		return a.applyTimezone(current)
	case "add_dns":
		return a.applyAddDNS(current)
	case "remove_dns":
		return a.applyRemoveDNS(current)
	case "add_hosts":
		return a.applyAddHosts(current)
	case "remove_hosts":
		return a.applyRemoveHosts(current)
	case "set_locale":
		return a.applyLocale(current)
	case "set_keymap":
		return a.applyKeymap(current)
	case "set_ntp":
		return a.applyNTP(current)
	}
	return current, nil
}

func (a *semanticAction) Revert(current *state.SystemState) (*state.SystemState, error) {
	verb := a.Params["verb"]
	for _, path := range a.affectedFiles() {
		if err := a.b.restoreFile(path); err != nil {
			log.Warn("config revert", "verb", verb, "path", path, "err", err)
		}
	}
	switch verb {
	case "set_hostname":
		hostname := a.Params["_old_hostname"]
		if hostname != "" {
			exec.Command("hostnamectl", "set-hostname", hostname).Run()
		}
	case "set_timezone":
		tz := a.Params["_old_tz"]
		if tz != "" {
			exec.Command("timedatectl", "set-timezone", tz).Run()
		}
	case "set_locale":
		loc := a.Params["_old_locale"]
		if loc != "" {
			exec.Command("update-locale", "LANG="+loc).Run()
		}
	case "set_keymap":
		km := a.Params["_old_keymap"]
		if km != "" {
			exec.Command("localectl", "set-keymap", km).Run()
		}
	case "set_ntp":
		val := a.Params["_old_ntp"]
		if val == "true" {
			exec.Command("timedatectl", "set-ntp", "true").Run()
		} else {
			exec.Command("timedatectl", "set-ntp", "false").Run()
		}
	}
	return current, nil
}

func (a *semanticAction) affectedFiles() []string {
	switch a.Params["verb"] {
	case "set_hostname":
		return []string{"/etc/hostname", "/etc/hosts"}
	case "add_dns", "remove_dns":
		return []string{"/etc/resolv.conf"}
	case "add_hosts", "remove_hosts":
		return []string{"/etc/hosts"}
	}
	return nil
}

// --- set_hostname ---

func (a *semanticAction) planHostname(next *state.SystemState) (*state.SystemState, error) {
	hostname := a.Target()
	next.Configs["/etc/hostname"] = state.ConfigFileState{
		Path: "/etc/hostname", Content: []byte(hostname + "\n"),
		Checksum: sha256sum(hostname + "\n"), Mode: 0644,
	}
	// also update /etc/hosts 127.0.1.1 line
	content := a.readFile("/etc/hosts")
	lines := strings.Split(string(content), "\n")
	for i, line := range lines {
		fields := strings.Fields(line)
		if len(fields) >= 2 && fields[0] == "127.0.1.1" {
			lines[i] = "127.0.1.1\t" + hostname
			break
		}
	}
	newContent := strings.Join(lines, "\n")
	next.Configs["/etc/hosts"] = state.ConfigFileState{
		Path: "/etc/hosts", Content: []byte(newContent),
		Checksum: sha256sum(newContent), Mode: 0644,
	}
	return next, nil
}

func (a *semanticAction) applyHostname(current *state.SystemState) (*state.SystemState, error) {
	hostname := a.Target()
	currHostname, _ := os.Hostname()
	a.Params["_old_hostname"] = currHostname

	if !a.b.simulate && runtime.GOOS == "linux" {
		a.writeFile("/etc/hostname", []byte(hostname+"\n"))
		exec.Command("hostnamectl", "set-hostname", hostname).Run()
	} else {
		a.b.simulateApply("/etc/hostname", hostname)
	}
	next, _ := a.planFiles(copyState(current))
	return next, nil
}

// --- set_timezone ---

func (a *semanticAction) planTimezone(next *state.SystemState) (*state.SystemState, error) {
	return planTimedatectlVerb(a, next, "timezone")
}

func (a *semanticAction) applyTimezone(current *state.SystemState) (*state.SystemState, error) {
	tz := a.Target()
	if runtime.GOOS == "linux" {
		out, _ := exec.Command("timedatectl", "show", "--property=Timezone", "--value").Output()
		a.Params["_old_tz"] = strings.TrimSpace(string(out))
	}
	if !a.b.simulate && runtime.GOOS == "linux" {
		exec.Command("timedatectl", "set-timezone", tz).Run()
	} else {
		a.b.simulateApply("/etc/timezone", tz)
	}
	return copyState(current), nil
}

// --- DNS ---

func (a *semanticAction) planDNS(next *state.SystemState) (*state.SystemState, error) {
	ip := a.Target()
	resolv := a.readFile("/etc/resolv.conf")
	var newContent string
	if a.Params["verb"] == "add_dns" {
		newContent = string(resolv)
		if !strings.Contains(newContent, ip) {
			newContent = strings.TrimSpace(newContent) + "\nnameserver " + ip + "\n"
		}
	} else {
		lines := strings.Split(string(resolv), "\n")
		var kept []string
		for _, line := range lines {
			if !strings.HasPrefix(strings.TrimSpace(line), "nameserver") || !strings.Contains(line, ip) {
				kept = append(kept, line)
			}
		}
		newContent = strings.Join(kept, "\n")
	}
	next.Configs["/etc/resolv.conf"] = state.ConfigFileState{
		Path: "/etc/resolv.conf", Content: []byte(newContent),
		Checksum: sha256sum(newContent), Mode: 0644,
	}
	return next, nil
}

func (a *semanticAction) applyAddDNS(current *state.SystemState) (*state.SystemState, error) {
	ip := a.Target()
	if !a.b.simulate && runtime.GOOS == "linux" {
		a.backupFile("/etc/resolv.conf")
		content := a.readFile("/etc/resolv.conf")
		if !strings.Contains(string(content), ip) {
			newContent := strings.TrimSpace(string(content)) + "\nnameserver " + ip + "\n"
			a.writeFile("/etc/resolv.conf", []byte(newContent))
		}
	} else {
		a.b.simulateApply("/etc/resolv.conf", "add nameserver "+ip)
	}
	return a.planFiles(copyState(current))
}

func (a *semanticAction) applyRemoveDNS(current *state.SystemState) (*state.SystemState, error) {
	ip := a.Target()
	if !a.b.simulate && runtime.GOOS == "linux" {
		a.backupFile("/etc/resolv.conf")
		content := a.readFile("/etc/resolv.conf")
		lines := strings.Split(string(content), "\n")
		var kept []string
		for _, line := range lines {
			if !strings.HasPrefix(strings.TrimSpace(line), "nameserver") || !strings.Contains(line, ip) {
				kept = append(kept, line)
			}
		}
		a.writeFile("/etc/resolv.conf", []byte(strings.Join(kept, "\n")))
	} else {
		a.b.simulateApply("/etc/resolv.conf", "remove nameserver "+ip)
	}
	return a.planFiles(copyState(current))
}

// --- Hosts entries ---

func (a *semanticAction) planHosts(next *state.SystemState) (*state.SystemState, error) {
	content := a.readFile("/etc/hosts")
	ip := a.Target()
	hostname := a.Params["hostname"]
	var newContent string
	if a.Params["verb"] == "add_hosts" {
		newContent = strings.TrimSpace(string(content)) + "\n" + ip + "\t" + hostname + "\n"
	} else {
		lines := strings.Split(string(content), "\n")
		var kept []string
		for _, line := range lines {
			if !strings.HasPrefix(strings.TrimSpace(line), ip) {
				kept = append(kept, line)
			}
		}
		newContent = strings.Join(kept, "\n")
	}
	next.Configs["/etc/hosts"] = state.ConfigFileState{
		Path: "/etc/hosts", Content: []byte(newContent),
		Checksum: sha256sum(newContent), Mode: 0644,
	}
	return next, nil
}

func (a *semanticAction) applyAddHosts(current *state.SystemState) (*state.SystemState, error) {
	ip := a.Target()
	hostname := a.Params["hostname"]
	if !a.b.simulate && runtime.GOOS == "linux" {
		a.backupFile("/etc/hosts")
		content := a.readFile("/etc/hosts")
		newContent := strings.TrimSpace(string(content)) + "\n" + ip + "\t" + hostname + "\n"
		a.writeFile("/etc/hosts", []byte(newContent))
	} else {
		a.b.simulateApply("/etc/hosts", ip+"\t"+hostname)
	}
	return a.planFiles(copyState(current))
}

func (a *semanticAction) applyRemoveHosts(current *state.SystemState) (*state.SystemState, error) {
	ip := a.Target()
	if !a.b.simulate && runtime.GOOS == "linux" {
		a.backupFile("/etc/hosts")
		content := a.readFile("/etc/hosts")
		lines := strings.Split(string(content), "\n")
		var kept []string
		for _, line := range lines {
			if !strings.HasPrefix(strings.TrimSpace(line), ip) {
				kept = append(kept, line)
			}
		}
		a.writeFile("/etc/hosts", []byte(strings.Join(kept, "\n")))
	} else {
		a.b.simulateApply("/etc/hosts", "remove "+ip)
	}
	return a.planFiles(copyState(current))
}

// --- locale ---

func (a *semanticAction) planLocale(next *state.SystemState) (*state.SystemState, error) {
	return planTimedatectlVerb(a, next, "locale")
}

func (a *semanticAction) applyLocale(current *state.SystemState) (*state.SystemState, error) {
	locale := a.Target()
	if runtime.GOOS == "linux" {
		out, _ := exec.Command("localectl", "status").Output()
		for _, line := range strings.Split(string(out), "\n") {
			if strings.Contains(line, "LANG=") {
				parts := strings.SplitN(line, "=", 2)
				if len(parts) == 2 {
					a.Params["_old_locale"] = strings.TrimSpace(parts[1])
				}
				break
			}
		}
	}
	if !a.b.simulate && runtime.GOOS == "linux" {
		exec.Command("update-locale", "LANG="+locale).Run()
	} else {
		a.b.simulateApply("/etc/default/locale", "LANG="+locale)
	}
	return copyState(current), nil
}

// --- keymap ---

func (a *semanticAction) planKeymap(next *state.SystemState) (*state.SystemState, error) {
	return planFileContent(a, next, "/etc/vconsole.conf")
}

func (a *semanticAction) applyKeymap(current *state.SystemState) (*state.SystemState, error) {
	km := a.Target()
	if runtime.GOOS == "linux" {
		out, _ := exec.Command("localectl", "status").Output()
		for _, line := range strings.Split(string(out), "\n") {
			if strings.Contains(line, "Keymap:") {
				parts := strings.SplitN(line, ":", 2)
				if len(parts) == 2 {
					a.Params["_old_keymap"] = strings.TrimSpace(parts[1])
				}
				break
			}
		}
	}
	if !a.b.simulate && runtime.GOOS == "linux" {
		exec.Command("localectl", "set-keymap", km).Run()
	} else {
		a.b.simulateApply("/etc/vconsole.conf", "KEYMAP="+km)
	}
	return copyState(current), nil
}

// --- NTP ---

func (a *semanticAction) planNTP(next *state.SystemState) (*state.SystemState, error) {
	return planTimedatectlVerb(a, next, "ntp")
}

func (a *semanticAction) applyNTP(current *state.SystemState) (*state.SystemState, error) {
	enable := a.Target() == "true" || a.Target() == "1"
	val := fmt.Sprintf("%v", enable)
	if runtime.GOOS == "linux" {
		out, _ := exec.Command("timedatectl", "show", "--property=NTP", "--value").Output()
		a.Params["_old_ntp"] = strings.TrimSpace(string(out))
	}
	if !a.b.simulate && runtime.GOOS == "linux" {
		exec.Command("timedatectl", "set-ntp", val).Run()
	} else {
		a.b.simulateApply("timedatectl", "set-ntp="+val)
	}
	return copyState(current), nil
}

// --- helpers ---

func (a *semanticAction) readFile(path string) []byte {
	if a.b.simulate || runtime.GOOS != "linux" {
		return nil
	}
	data, _ := os.ReadFile(path)
	return data
}

func (a *semanticAction) writeFile(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return err
	}
	return atomicWriteFile(path, data, 0644)
}

func (a *semanticAction) backupFile(path string) error {
	content, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	a.b.storeBackup(path, content)
	return a.b.backupFile(path, content)
}

func planFileContent(a *semanticAction, next *state.SystemState, path string) (*state.SystemState, error) {
	val := a.Target()
	content := val + "\n"
	next.Configs[path] = state.ConfigFileState{
		Path: path, Content: []byte(content),
		Checksum: sha256sum(content), Mode: 0644,
	}
	return next, nil
}

func planTimedatectlVerb(a *semanticAction, next *state.SystemState, _ string) (*state.SystemState, error) {
	return next, nil
}

func sha256sum(s string) string {
	h := sha256.Sum256([]byte(s))
	return fmt.Sprintf("%x", h)
}
