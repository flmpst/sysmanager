package commands

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"strings"

	"github.com/godbus/dbus/v5"
)

func configChecksum(obj dbus.BusObject, path string) string {
	var content string
	if err := obj.Call(Iface+".ReadConfig", 0, path).Store(&content); err != nil {
		return ""
	}
	sum := sha256.Sum256([]byte(content))
	return fmt.Sprintf("%x", sum)
}

func configParams(content, operation, checksum string) string {
	params := map[string]string{"content": content, "operation": operation}
	if checksum != "" {
		params["expected_checksum"] = checksum
	}
	b, _ := json.Marshal(params)
	return string(b)
}

func isConflictErr(err error) bool {
	return err != nil && strings.Contains(err.Error(), "conflict:")
}

func runConfigTx(obj dbus.BusObject, path, content, operation, title string, force bool) {
	checksum := configChecksum(obj, path)
	params := configParams(content, operation, checksum)

	var txID string
	if err := obj.Call(Iface+".BeginTransaction", 0).Store(&txID); err != nil {
		Fatal("error: %v", err)
	}
	if err := obj.Call(Iface+".AddAction", 0, txID, "modify_config", path, params).Store(); err != nil {
		Fatal("error: %v", err)
	}

	fmt.Println(title)
	var preview string
	if err := obj.Call(Iface+".Preview", 0, txID).Store(&preview); err != nil {
		cancelTx(obj, txID)
		Fatal("error: %v", err)
	}
	rendered := RenderDiff(preview)
	if !hasChanges(rendered) {
		cancelTx(obj, txID)
		fmt.Println("  nothing to do")
		return
	}
	fmt.Println(rendered)

	if !Confirm("Continue?") {
		cancelTx(obj, txID)
		fmt.Println("cancelled")
		os.Exit(0)
	}

	var result string
	err := obj.Call(Iface+".Commit", 0, txID).Store(&result)
	if err == nil {
		fmt.Println("  committed")
		return
	}
	cancelTx(obj, txID)

	if !isConflictErr(err) {
		Fatal("error: %v", err)
	}

	fmt.Fprintf(os.Stderr, "conflict: %s has been modified externally\n", path)
	if force {
		fmt.Println("  --force: overwriting external changes")
		params = configParams(content, operation, "")
		RunTx(obj, "modify_config", path, params,
			fmt.Sprintf("Will overwrite (forced): %s", path))
		return
	}

	switch promptConflict() {
	case "overwrite":
		params = configParams(content, operation, "")
		RunTx(obj, "modify_config", path, params,
			fmt.Sprintf("Will overwrite (forced): %s", path))
	case "edit":
		merged, ok := editMerged(obj, path)
		if !ok {
			fmt.Println("cancelled")
			os.Exit(1)
		}
		runConfigTx(obj, path, merged, "replace",
			fmt.Sprintf("Will replace with edited content: %s (%d bytes)", path, len(merged)), false)
	default:
		fmt.Println("cancelled")
		os.Exit(1)
	}
}

func promptConflict() string {
	fmt.Print("action: [o]verwrite external changes / [e]dit merged content / [c]ancel [c] ")
	var answer string
	fmt.Scanln(&answer)
	switch strings.ToLower(strings.TrimSpace(answer)) {
	case "o", "overwrite":
		return "overwrite"
	case "e", "edit":
		return "edit"
	}
	return "cancel"
}

// editMerged fetches the current (externally modified) content and opens it
// in $EDITOR so the user can produce the final merged version.
func editMerged(obj dbus.BusObject, path string) (string, bool) {
	var current string
	if err := obj.Call(Iface+".ReadConfig", 0, path).Store(&current); err != nil {
		fmt.Fprintf(os.Stderr, "error: cannot read current content: %v\n", err)
		return "", false
	}

	tmp, err := os.CreateTemp("", "sysman-merge-*")
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		return "", false
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.WriteString(current); err != nil {
		tmp.Close()
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		return "", false
	}
	tmp.Close()

	editor := os.Getenv("EDITOR")
	if editor == "" {
		editor = "vi"
	}
	cmd := exec.Command(editor, tmp.Name())
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "error: editor exited with: %v\n", err)
		return "", false
	}

	edited, err := os.ReadFile(tmp.Name())
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		return "", false
	}
	return string(edited), true
}

func configArgs(args []string, min int, usage string) ([]string, bool) {
	force := false
	var rest []string
	for _, a := range args {
		if a == "--force" || a == "-f" {
			force = true
		} else {
			rest = append(rest, a)
		}
	}
	if len(rest) < min {
		Fatal("usage: %s", usage)
	}
	return rest, force
}

func handleFileReplace(conn *dbus.Conn, obj dbus.BusObject, args []string) {
	rest, force := configArgs(args, 2, "sysman config file replace <path> <content> [--force]")
	runConfigTx(obj, rest[0], rest[1], "replace",
		fmt.Sprintf("Will replace: %s (%d bytes)", rest[0], len(rest[1])), force)
}

func handleFileAppend(conn *dbus.Conn, obj dbus.BusObject, args []string) {
	rest, force := configArgs(args, 2, "sysman config file append <path> <content> [--force]")
	runConfigTx(obj, rest[0], rest[1], "append",
		fmt.Sprintf("Will append to: %s (%d bytes)", rest[0], len(rest[1])), force)
}

func handleFileRemoveLine(conn *dbus.Conn, obj dbus.BusObject, args []string) {
	rest, force := configArgs(args, 2, "sysman config file remove-line <path> <content> [--force]")
	runConfigTx(obj, rest[0], rest[1], "remove",
		fmt.Sprintf("Will remove lines matching %q from: %s", rest[1], rest[0]), force)
}

func handleConfigSet(conn *dbus.Conn, obj dbus.BusObject, args []string) {
	rest, force := configArgs(args, 2, "sysman config set <path> <content> [--force]")
	content := strings.Join(rest[1:], " ")
	runConfigTx(obj, rest[0], content, "replace",
		fmt.Sprintf("Will replace: %s (%d bytes)", rest[0], len(content)), force)
}

func handleConfigGet(conn *dbus.Conn, obj dbus.BusObject, args []string) {
	if len(args) < 1 {
		Fatal("usage: sysman config get <path>")
	}
	path := args[0]

	var content string
	err := obj.Call(Iface+".ReadConfig", 0, path).Store(&content)
	if err != nil {
		Fatal("error: %v", err)
	}
	fmt.Fprint(os.Stdout, content)
	if len(content) > 0 && content[len(content)-1] != '\n' {
		fmt.Fprintln(os.Stdout)
	}
}

// --- Semantic config ---

func handleSemanticSet(verb string) func(*dbus.Conn, dbus.BusObject, []string) {
	return func(conn *dbus.Conn, obj dbus.BusObject, args []string) {
		if len(args) < 1 {
			Fatal("usage: sysman config set %s <value>", verb[len("set_"):])
		}
		value := strings.Join(args, " ")
		params := fmt.Sprintf(`{"verb":"%s"}`, verb)
		RunTx(obj, "semantic_config", value, params,
			fmt.Sprintf("Will set %s: %s", verb[len("set_"):], value))
	}
}

func handleDNSAdd(conn *dbus.Conn, obj dbus.BusObject, args []string) {
	if len(args) < 1 {
		Fatal("usage: sysman config add dns <ip>")
	}
	ip := args[0]
	params := `{"verb":"add_dns"}`
	RunTx(obj, "semantic_config", ip, params,
		fmt.Sprintf("Will add DNS server: %s", ip))
}

func handleDNSRemove(conn *dbus.Conn, obj dbus.BusObject, args []string) {
	if len(args) < 1 {
		Fatal("usage: sysman config remove dns <ip>")
	}
	ip := args[0]
	params := `{"verb":"remove_dns"}`
	RunTx(obj, "semantic_config", ip, params,
		fmt.Sprintf("Will remove DNS server: %s", ip))
}

func handleHostsAdd(conn *dbus.Conn, obj dbus.BusObject, args []string) {
	if len(args) < 2 {
		Fatal("usage: sysman config add hosts <ip> <hostname>")
	}
	ip := args[0]
	hostname := args[1]
	params := fmt.Sprintf(`{"verb":"add_hosts","hostname":"%s"}`, EscapeJSON(hostname))
	RunTx(obj, "semantic_config", ip, params,
		fmt.Sprintf("Will add hosts entry: %s %s", ip, hostname))
}

func handleHostsRemove(conn *dbus.Conn, obj dbus.BusObject, args []string) {
	if len(args) < 1 {
		Fatal("usage: sysman config remove hosts <ip>")
	}
	ip := args[0]
	params := `{"verb":"remove_hosts"}`
	RunTx(obj, "semantic_config", ip, params,
		fmt.Sprintf("Will remove hosts entries for IP: %s", ip))
}
