package config

import (
	"crypto/sha256"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/flmpst/sysmanager/libsyscore/log"
	"github.com/flmpst/sysmanager/libsyscore/state"
	"github.com/flmpst/sysmanager/libsyscore/transaction"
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
	case "set_hostname":
		return validateHostname(a.Target())
	case "set_timezone":
		return validateTimezone(a.Target())
	case "set_locale":
		return validateLocale(a.Target())
	case "set_keymap":
		return validateKeymap(a.Target())
	case "set_ntp":
		return validateNTP(a.Target())
	case "add_dns", "remove_dns":
		return validateIP(a.Target())
	case "add_hosts", "remove_hosts":
		if err := validateIP(a.Target()); err != nil {
			return err
		}
		return validateHostname(a.Params["hostname"])
	}
	return fmt.Errorf("config: unknown semantic verb %q", verb)
}

func validateHostname(name string) error {
	if name == "" {
		return fmt.Errorf("config: hostname is empty")
	}
	if len(name) > 253 {
		return fmt.Errorf("config: hostname too long: %d", len(name))
	}
	if strings.Contains(name, "..") {
		return fmt.Errorf("config: hostname contains consecutive dots: %q", name)
	}
	for _, label := range strings.Split(name, ".") {
		if label == "" {
			return fmt.Errorf("config: hostname contains empty label: %q", name)
		}
		if len(label) > 63 {
			return fmt.Errorf("config: hostname label too long: %q", label)
		}
		if label[0] == '-' || label[len(label)-1] == '-' {
			return fmt.Errorf("config: hostname label starts or ends with hyphen: %q", label)
		}
		for _, r := range label {
			if !((r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-') {
				return fmt.Errorf("config: hostname contains invalid character %q: %q", r, name)
			}
		}
	}
	return nil
}

func validateIP(ip string) error {
	if ip == "" {
		return fmt.Errorf("config: IP address is empty")
	}
	if net.ParseIP(ip) == nil {
		return fmt.Errorf("config: invalid IP address: %q", ip)
	}
	return nil
}

func validateTimezone(tz string) error {
	if tz == "" {
		return fmt.Errorf("config: timezone is empty")
	}
	if strings.Contains(tz, "..") || strings.ContainsRune(tz, '\\') ||
		strings.HasPrefix(tz, "/") || strings.HasSuffix(tz, "/") || strings.Contains(tz, "//") {
		return fmt.Errorf("config: invalid timezone path: %q", tz)
	}
	for _, r := range tz {
		if !((r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') ||
			r == '/' || r == '_' || r == '-' || r == '+') {
			return fmt.Errorf("config: timezone contains invalid character %q: %q", r, tz)
		}
	}
	if tz != "UTC" && !strings.Contains(tz, "/") {
		return fmt.Errorf("config: timezone must be UTC or in Area/Location format: %q", tz)
	}
	return nil
}

func validateLocale(loc string) error {
	if loc == "" {
		return fmt.Errorf("config: locale is empty")
	}
	for _, r := range loc {
		if !((r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') ||
			r == '_' || r == '-' || r == '.' || r == '@') {
			return fmt.Errorf("config: locale contains invalid character %q: %q", r, loc)
		}
	}
	return nil
}

func validateKeymap(km string) error {
	if km == "" {
		return fmt.Errorf("config: keymap is empty")
	}
	for _, r := range km {
		if !((r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') ||
			r == '_' || r == '-' || r == '+' || r == '.') {
			return fmt.Errorf("config: keymap contains invalid character %q: %q", r, km)
		}
	}
	return nil
}

func validateNTP(val string) error {
	if val != "true" && val != "false" && val != "1" && val != "0" {
		return fmt.Errorf("config: NTP value must be true/false/1/0: %q", val)
	}
	return nil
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

func runCmd(name string, args ...string) error {
	cmd := exec.Command(name, args...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("%s %s: %s: %w", name, strings.Join(args, " "), strings.TrimSpace(string(out)), err)
	}
	return nil
}

func (a *semanticAction) Revert(current *state.SystemState) (*state.SystemState, error) {
	verb := a.Params["verb"]
	for _, path := range a.affectedFiles() {
		if err := a.b.restoreFile(path); err != nil {
			log.Warn("config revert", "verb", verb, "path", path, "err", err)
		}
	}
	var err error
	switch verb {
	case "set_hostname":
		hostname := a.Params["_old_hostname"]
		if hostname != "" {
			err = runCmd("hostnamectl", "set-hostname", hostname)
		}
	case "set_timezone":
		tz := a.Params["_old_tz"]
		if tz != "" {
			err = runCmd("timedatectl", "set-timezone", tz)
		}
	case "set_locale":
		loc := a.Params["_old_locale"]
		if loc != "" {
			err = runCmd("update-locale", "LANG="+loc)
		}
	case "set_keymap":
		km := a.Params["_old_keymap"]
		if km != "" {
			err = runCmd("localectl", "set-keymap", km)
		}
	case "set_ntp":
		val := a.Params["_old_ntp"]
		if val == "true" {
			err = runCmd("timedatectl", "set-ntp", "true")
		} else {
			err = runCmd("timedatectl", "set-ntp", "false")
		}
	}
	if err != nil {
		return nil, fmt.Errorf("config revert %s: %w", verb, err)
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
		if err := a.writeFile("/etc/hostname", []byte(hostname+"\n")); err != nil {
			return nil, fmt.Errorf("write /etc/hostname: %w", err)
		}
		if err := runCmd("hostnamectl", "set-hostname", hostname); err != nil {
			return nil, err
		}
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
		if err := runCmd("timedatectl", "set-timezone", tz); err != nil {
			return nil, err
		}
	} else {
		a.b.simulateApply("/etc/timezone", tz)
	}
	return copyState(current), nil
}

// --- DNS ---

// hasNameserver reports whether /etc/resolv.conf content already contains an
// exact "nameserver <ip>" entry (no substring false-positives).
func hasNameserver(content, ip string) bool {
	for _, line := range strings.Split(content, "\n") {
		fields := strings.Fields(line)
		if len(fields) == 2 && fields[0] == "nameserver" && fields[1] == ip {
			return true
		}
	}
	return false
}

func removeNameserver(content, ip string) string {
	var kept []string
	for _, line := range strings.Split(content, "\n") {
		fields := strings.Fields(line)
		if len(fields) == 2 && fields[0] == "nameserver" && fields[1] == ip {
			continue
		}
		kept = append(kept, line)
	}
	return strings.Join(kept, "\n")
}

// hasHostsEntry reports whether /etc/hosts content already contains an exact
// "<ip>\t<hostname>" (or whitespace-separated) entry.
func hasHostsEntry(content, ip, hostname string) bool {
	for _, line := range strings.Split(content, "\n") {
		fields := strings.Fields(line)
		if len(fields) >= 2 && fields[0] == ip && fields[1] == hostname {
			return true
		}
	}
	return false
}

func (a *semanticAction) planDNS(next *state.SystemState) (*state.SystemState, error) {
	ip := a.Target()
	resolv := a.readFile("/etc/resolv.conf")
	var newContent string
	if a.Params["verb"] == "add_dns" {
		newContent = string(resolv)
		if !hasNameserver(newContent, ip) {
			newContent = strings.TrimSpace(newContent) + "\nnameserver " + ip + "\n"
		}
	} else {
		newContent = removeNameserver(string(resolv), ip)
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
		content := a.readFile("/etc/resolv.conf")
		if !hasNameserver(string(content), ip) {
			a.backupFile("/etc/resolv.conf")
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
		content := a.readFile("/etc/resolv.conf")
		if hasNameserver(string(content), ip) {
			a.backupFile("/etc/resolv.conf")
			a.writeFile("/etc/resolv.conf", []byte(removeNameserver(string(content), ip)))
		}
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
		newContent = strings.TrimSpace(string(content))
		if !hasHostsEntry(string(content), ip, hostname) {
			newContent += "\n" + ip + "\t" + hostname + "\n"
		} else {
			newContent = string(content)
		}
	} else {
		lines := strings.Split(string(content), "\n")
		var kept []string
		for _, line := range lines {
			fields := strings.Fields(line)
			if len(fields) >= 1 && fields[0] == ip {
				continue
			}
			kept = append(kept, line)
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
		content := a.readFile("/etc/hosts")
		if !hasHostsEntry(string(content), ip, hostname) {
			a.backupFile("/etc/hosts")
			newContent := strings.TrimSpace(string(content)) + "\n" + ip + "\t" + hostname + "\n"
			a.writeFile("/etc/hosts", []byte(newContent))
		}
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
			fields := strings.Fields(line)
			if len(fields) >= 1 && fields[0] == ip {
				continue
			}
			kept = append(kept, line)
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
		if err := runCmd("update-locale", "LANG="+locale); err != nil {
			return nil, err
		}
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
		if err := runCmd("localectl", "set-keymap", km); err != nil {
			return nil, err
		}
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
		if err := runCmd("timedatectl", "set-ntp", val); err != nil {
			return nil, err
		}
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
