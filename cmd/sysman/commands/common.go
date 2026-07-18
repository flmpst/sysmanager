package commands

import (
	"encoding/json"
	"fmt"
	"os"
	"os/signal"
	"sort"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/godbus/dbus/v5"
)

var (
	currentTx   string
	currentTxMu sync.Mutex
	currentObj  dbus.BusObject
)

// TxReason is an optional human-readable reason attached to transactions,
// set via the global --reason flag.
var TxReason string

// StripGlobalFlags removes global flags (currently --reason) from args and
// returns the remaining args.
func StripGlobalFlags(args []string) []string {
	var rest []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--reason" && i+1 < len(args) {
			TxReason = args[i+1]
			i++
			continue
		}
		if strings.HasPrefix(a, "--reason=") {
			TxReason = strings.TrimPrefix(a, "--reason=")
			continue
		}
		rest = append(rest, a)
	}
	return rest
}

func init() {
	c := make(chan os.Signal, 1)
	signal.Notify(c, os.Interrupt)
	go func() {
		for range c {
			currentTxMu.Lock()
			tx := currentTx
			obj := currentObj
			currentTxMu.Unlock()
			if tx != "" && obj != nil {
				obj.Call(Iface+".CancelTransaction", 0, tx).Store()
			}
			os.Exit(130)
		}
	}()
}

const (
	BusName    = "org.flmp.SysManager"
	ObjectPath = "/org/flmp/SysManager"
	Iface      = "org.flmp.SysManager"
)

type actionDef struct {
	Type   string
	Target string
	Params string
}

func RunTx(obj dbus.BusObject, actType, target, paramsJSON, title string) {
	RunMultiTx(obj, []actionDef{{Type: actType, Target: target, Params: paramsJSON}}, title)
}

func RunMultiTx(obj dbus.BusObject, actions []actionDef, title string) {
	runMultiTx(obj, actions, title, true)
}

func runMultiTx(obj dbus.BusObject, actions []actionDef, title string, retryOnStale bool) {
	var txID string
	err := obj.Call(Iface+".BeginTransaction", 0).Store(&txID)
	if err != nil {
		Fatal("error: %v", err)
	}

	currentTxMu.Lock()
	currentTx = txID
	currentObj = obj
	currentTxMu.Unlock()

	defer func() {
		currentTxMu.Lock()
		currentTx = ""
		currentObj = nil
		currentTxMu.Unlock()
	}()

	if TxReason != "" {
		obj.Call(Iface+".SetReason", 0, txID, TxReason).Store()
	}

	for _, a := range actions {
		err = obj.Call(Iface+".AddAction", 0, txID, a.Type, a.Target, a.Params).Store()
		if err != nil {
			Fatal("error: %v", err)
		}
	}

	fmt.Println(title)

	var preview string
	err = obj.Call(Iface+".Preview", 0, txID).Store(&preview)
	if err != nil {
		Fatal("error: %v", err)
	}
	rendered := RenderDiff(preview)

	if !hasChanges(rendered) {
		cancelTx(obj, txID)
		if len(actions) == 1 && actions[0].Type == "install" {
			fmt.Printf("  package %s is already installed\n", actions[0].Target)
		} else {
			fmt.Println("  nothing to do")
		}
		return
	}

	fmt.Println(rendered)

	if !Confirm("Continue?") {
		cancelTx(obj, txID)
		fmt.Println("cancelled")
		os.Exit(0)
	}

	var result string
	err = obj.Call(Iface+".Commit", 0, txID).Store(&result)
	if err != nil {
		cancelTx(obj, txID)
		if retryOnStale && strings.Contains(err.Error(), "state changed since transaction was created") {
			fmt.Println("  system state changed — re-previewing against the new state...")
			runMultiTx(obj, actions, title, false)
			return
		}
		Fatal("error: %v", err)
	}

	type commitResult struct {
		Success    bool   `json:"success"`
		TxID       string `json:"transaction_id"`
		DurationMs int64  `json:"duration_ms"`
	}
	var cr commitResult
	if jErr := json.Unmarshal([]byte(result), &cr); jErr == nil && cr.Success {
		fmt.Printf("  committed in %dms\n", cr.DurationMs)
	} else {
		fmt.Println("  committed")
	}
}

func cancelTx(obj dbus.BusObject, txID string) {
	obj.Call(Iface+".CancelTransaction", 0, txID).Store()
}

func hasChanges(pretty string) bool {
	return !strings.Contains(pretty, "(no changes)")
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
	"flatpak", "snapd",
	"sudo", "doas",
	"bash", "zsh", "fish", "dash",
	"htop", "btop", "iftop", "iotop",
	"neofetch", "fastfetch", "screenfetch",
	"tmux", "screen", "byobu",
}

func runSimple(actType string) func(*dbus.Conn, dbus.BusObject, []string) {
	return func(conn *dbus.Conn, obj dbus.BusObject, args []string) {
		if len(args) < 1 {
			Fatal("usage: sysman %s <name> [--no-suggest]", actType)
		}

		noSuggest := false
		names := args
		if len(args) > 1 && args[len(args)-1] == "--no-suggest" {
			noSuggest = true
			names = args[:len(args)-1]
		}

		if !noSuggest && (actType == "install" || actType == "remove") {
			names = suggestNames(obj, names)
		}

		var actions []actionDef
		for _, name := range names {
			actions = append(actions, actionDef{Type: actType, Target: name, Params: "{}"})
		}

		targets := strings.Join(names, ", ")
		RunMultiTx(obj, actions, fmt.Sprintf("Will %s: %s", actType, targets))
	}
}

// runRemove handles `sysman remove` with optional --purge (also deletes the
// package's well-known config files, transactionally, with backup).
func runRemove(conn *dbus.Conn, obj dbus.BusObject, args []string) {
	if len(args) < 1 {
		Fatal("usage: sysman remove <name> [--purge] [--no-suggest]")
	}
	purge := false
	noSuggest := false
	var names []string
	for _, a := range args {
		switch a {
		case "--purge":
			purge = true
		case "--no-suggest":
			noSuggest = true
		default:
			names = append(names, a)
		}
	}
	if len(names) < 1 {
		Fatal("usage: sysman remove <name> [--purge] [--no-suggest]")
	}
	if !noSuggest {
		names = suggestNames(obj, names)
	}

	var actions []actionDef
	for _, name := range names {
		actions = append(actions, actionDef{Type: "remove", Target: name, Params: "{}"})
	}
	if purge {
		for _, name := range names {
			for _, candidate := range []string{
				"/etc/" + name + ".conf",
				"/etc/default/" + name,
			} {
				var existing string
				if err := obj.Call(Iface+".ReadConfig", 0, candidate).Store(&existing); err == nil && existing != "" {
					actions = append(actions, actionDef{
						Type:   "modify_config",
						Target: candidate,
						Params: `{"operation":"delete"}`,
					})
				}
			}
		}
	}

	title := fmt.Sprintf("Will remove: %s", strings.Join(names, ", "))
	if purge {
		title += " (with config purge)"
	}
	RunMultiTx(obj, actions, title)
}

func suggestNames(obj dbus.BusObject, names []string) []string {
	result := make([]string, len(names))
	for i, name := range names {
		result[i] = suggestOne(obj, name)
	}
	return result
}

type suggestion struct {
	Name  string  `json:"name"`
	Score float64 `json:"score"`
}

func suggestOne(obj dbus.BusObject, name string) string {
	if name == "" {
		return name
	}

	// try daemon first
	exact, suggestions := daemonSuggestions(obj, name)
	if exact {
		if len(suggestions) > 0 {
			fmt.Fprintf(os.Stderr, "Package %q not found.\n\nPossible matches:\n", name)
			for i, s := range suggestions {
				fmt.Fprintf(os.Stderr, "  %d) %s (score: %.2f)\n", i+1, s.Name, s.Score)
			}
			fmt.Fprintln(os.Stderr)
			if len(suggestions) == 1 {
				if Confirm(fmt.Sprintf("Use %s?", suggestions[0].Name)) {
					return suggestions[0].Name
				}
			} else {
				fmt.Fprintf(os.Stderr, "Select a package [1-%d] or press Enter to abort: ", len(suggestions))
				var answer string
				fmt.Scanln(&answer)
				if answer != "" {
					idx := 0
					if _, err := fmt.Sscanf(answer, "%d", &idx); err == nil && idx >= 1 && idx <= len(suggestions) {
						return suggestions[idx-1].Name
					}
				}
				os.Exit(0)
			}
			os.Exit(0)
		}
		return name // exact match
	}

	// daemon unavailable or said "no match, no suggestions" — fallback
	for _, k := range commonPackages {
		if name == k {
			return name
		}
	}

	var candidates []struct {
		name string
		dist int
	}
	for _, k := range commonPackages {
		d := levenshtein(name, k)
		if d <= 2 || strings.HasPrefix(k, name) || strings.HasPrefix(name, k) {
			candidates = append(candidates, struct {
				name string
				dist int
			}{k, d})
		}
	}

	if len(candidates) > 0 {
		sort.Slice(candidates, func(i, j int) bool {
			return candidates[i].dist < candidates[j].dist
		})
		best := candidates[0].name
		fmt.Fprintf(os.Stderr, "Package %q not found.\n\nDid you mean:\n  %s\n\n", name, best)
		if Confirm("Use this name?") {
			return best
		}
		return name
	}

	// No close match — warn but let user decide
	fmt.Fprintf(os.Stderr, "Package %q is not a known package.\n\n", name)
	if !Confirm("Install anyway?") {
		os.Exit(0)
	}
	return name
}

func daemonSuggestions(obj dbus.BusObject, name string) (responded bool, suggestions []suggestion) {
	var raw string
	var known bool
	err := obj.Call(Iface+".SuggestPackage", 0, name).Store(&raw, &known)
	if err != nil || raw == "" {
		return false, nil // daemon unavailable — use fallback
	}
	if known && raw == "[]" {
		return true, nil // exact match — use name as-is
	}
	if !known && raw == "[]" {
		return false, nil // daemon says no match, no suggestions — fallback to local
	}
	var result []suggestion
	if jErr := json.Unmarshal([]byte(raw), &result); jErr != nil {
		return false, nil
	}
	return true, result // has candidates
}

func stubHandler(name string) func(*dbus.Conn, dbus.BusObject, []string) {
	return func(conn *dbus.Conn, obj dbus.BusObject, args []string) {
		fmt.Printf("%s: not yet wired to DBus\n", name)
	}
}

func Confirm(prompt string) bool {
	fmt.Printf("%s [Y/n] ", prompt)
	var answer string
	fmt.Scanln(&answer)
	return answer == "" || strings.ToLower(answer) == "y" || strings.ToLower(answer) == "yes"
}

func Fatal(format string, args ...any) {
	fmt.Fprintf(os.Stderr, format+"\n", args...)
	os.Exit(1)
}

func PrettyJSON(raw string) string {
	var d diffData
	if err := json.Unmarshal([]byte(raw), &d); err != nil {
		return raw
	}
	if len(d.Entries) == 0 {
		return "  (no changes)"
	}
	var b strings.Builder
	type header struct{ component, key string }
	groups := make(map[header][]diffEntry)
	var order []header
	for _, e := range d.Entries {
		h := header{e.Component, e.Key}
		if _, ok := groups[h]; !ok {
			order = append(order, h)
		}
		groups[h] = append(groups[h], e)
	}
	for _, h := range order {
		entries := groups[h]
		typ := entries[0].Type
		icon := " "
		switch typ {
		case "added":
			icon = "+"
		case "removed":
			icon = "-"
		case "changed":
			icon = "~"
		}
		fmt.Fprintf(&b, "  %s %s/%s\n", icon, h.component, h.key)
		for _, e := range entries {
			switch e.Type {
			case "changed":
				fmt.Fprintf(&b, "      %s: %s → %s\n", e.Field, boolOnOff(e.Before), boolOnOff(e.After))
			case "added":
				if m, ok := e.After.(map[string]interface{}); ok {
					keys := make([]string, 0, len(m))
					for k := range m {
						keys = append(keys, k)
					}
					sort.Strings(keys)
					for _, k := range keys {
						fmt.Fprintf(&b, "      %s: %s\n", k, boolOnOff(m[k]))
					}
				}
			}
		}
	}
	return b.String()
}

func boolOnOff(v any) string {
	if b, ok := v.(bool); ok {
		if b {
			return "on"
		}
		return "off"
	}
	return fmt.Sprintf("%v", v)
}

func EscapeJSON(s string) string {
	s = strings.ReplaceAll(s, "\\", "\\\\")
	s = strings.ReplaceAll(s, "\"", "\\\"")
	s = strings.ReplaceAll(s, "\n", "\\n")
	return s
}

func dbusCall(obj dbus.BusObject, method string, args ...any) *dbus.Call {
	return obj.Call(Iface+"."+method, 0, args...)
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
