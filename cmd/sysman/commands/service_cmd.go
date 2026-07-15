package commands

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"strings"

	"github.com/godbus/dbus/v5"
)

type svcEntry struct {
	Name        string `json:"name"`
	Enabled     bool   `json:"enabled"`
	Running     bool   `json:"running"`
	Masked      bool   `json:"masked,omitempty"`
	Description string `json:"description,omitempty"`
}

func handleServiceList(conn *dbus.Conn, obj dbus.BusObject, args []string) {
	var raw string
	err := obj.Call(Iface+".ListServices", 0).Store(&raw)
	if err != nil {
		Fatal("error: %v", err)
	}
	var services []svcEntry
	if err := json.Unmarshal([]byte(raw), &services); err != nil {
		Fatal("error: %v", err)
	}
	if len(services) == 0 {
		fmt.Println("  (no services found)")
		return
	}
	for _, s := range services {
		status := "● "
		if !s.Running {
			status = "○ "
		}
		enabled := "disabled"
		if s.Enabled {
			enabled = "enabled"
		}
		if s.Masked {
			enabled = "masked"
		}
		desc := s.Description
		if desc == "" {
			desc = "—"
		}
		fmt.Fprintf(os.Stdout, "  %s %-30s %-10s %s\n", status, s.Name, enabled, desc)
	}
	fmt.Fprintf(os.Stderr, "\n  %d services\n", len(services))
}
func prompt(question, defaultVal string) string {
	fmt.Printf("  %s [%s]: ", question, defaultVal)
	var answer string
	fmt.Scanln(&answer)
	if answer == "" {
		return defaultVal
	}
	return answer
}

func readContentFromFile(path string) string {
	raw, err := os.ReadFile(path)
	if err != nil {
		Fatal("error reading %s: %v", path, err)
	}
	return string(raw)
}

func handleServiceCreate(conn *dbus.Conn, obj dbus.BusObject, args []string) {
	name := ""
	useEditor := false
	fromFile := ""
	for i := 0; i < len(args); i++ {
		switch {
		case args[i] == "--editor":
			useEditor = true
		case args[i] == "--from" && i+1 < len(args):
			i++
			fromFile = args[i]
		case name == "":
			name = args[i]
		}
	}
	if name == "" {
		Fatal("usage: sysman service create <name> [--editor] [--from <file>]")
	}
	base := strings.TrimSuffix(name, ".service")

	content := ""

	switch {
	case fromFile != "":
		content = readContentFromFile(fromFile)
	case useEditor:
		tpl := fmt.Sprintf(`[Unit]
Description=%s

[Service]
Type=simple
ExecStart=/usr/bin/%s

[Install]
WantedBy=multi-user.target
`, base, base)

		tmp, err := os.CreateTemp("", "sysman-*.service")
		if err != nil {
			Fatal("error: %v", err)
		}
		if _, err := tmp.WriteString(tpl); err != nil {
			os.Remove(tmp.Name())
			Fatal("error: %v", err)
		}
		tmp.Close()

		editor := os.Getenv("EDITOR")
		if editor == "" {
			editor = "vim"
		}
		cmd := exec.Command(editor, tmp.Name())
		cmd.Stdin = os.Stdin
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
		if err := cmd.Run(); err != nil {
			os.Remove(tmp.Name())
			Fatal("error: editor exited with: %v", err)
		}

		edited, err := os.ReadFile(tmp.Name())
		os.Remove(tmp.Name())
		if err != nil {
			Fatal("error: %v", err)
		}
		content = string(edited)
	default:
		desc := prompt("Description", base+" service")
		svcType := prompt("Type (simple/forking/oneshot)", "simple")
		execStart := prompt("ExecStart", "/usr/bin/"+base)
		wantedBy := prompt("WantedBy", "multi-user.target")

		content = fmt.Sprintf(`[Unit]
Description=%s

[Service]
Type=%s
ExecStart=%s

[Install]
WantedBy=%s
`, desc, svcType, execStart, wantedBy)
	}

	var txID string
	if err := obj.Call(Iface+".BeginTransaction", 0).Store(&txID); err != nil {
		Fatal("error: %v", err)
	}

	params := `{"content":"` + jsonEscape(content) + `"}`
	if err := obj.Call(Iface+".AddAction", 0, txID, "create_service", name, params).Store(); err != nil {
		cancelTx(obj, txID)
		Fatal("error: %v", err)
	}

	var preview string
	if err := obj.Call(Iface+".Preview", 0, txID).Store(&preview); err != nil {
		cancelTx(obj, txID)
		Fatal("error: %v", err)
	}

	rendered := RenderDiff(preview)
	fmt.Println(rendered)

	if !hasChanges(rendered) {
		cancelTx(obj, txID)
		fmt.Println("  nothing to do")
		os.Exit(0)
	}

	if !Confirm("Create this service?") {
		cancelTx(obj, txID)
		fmt.Println("cancelled")
		os.Exit(0)
	}

	var result string
	if err := obj.Call(Iface+".Commit", 0, txID).Store(&result); err != nil {
		Fatal("error: %v", err)
	}
	fmt.Printf("  service %s created\n", name)
}

func jsonEscape(s string) string {
	b := make([]byte, 0, len(s))
	for _, r := range s {
		switch r {
		case '"':
			b = append(b, '\\', '"')
		case '\\':
			b = append(b, '\\', '\\')
		case '\n':
			b = append(b, '\\', 'n')
		case '\t':
			b = append(b, '\\', 't')
		default:
			b = append(b, string(r)...)
		}
	}
	return string(b)
}

func handleServiceStatus(conn *dbus.Conn, obj dbus.BusObject, args []string) {
	if len(args) < 1 {
		Fatal("usage: sysman service status <name>")
	}
	name := args[0]

	var raw string
	err := obj.Call(Iface+".ListServices", 0).Store(&raw)
	if err != nil {
		Fatal("error: %v", err)
	}
	var services []svcEntry
	if err := json.Unmarshal([]byte(raw), &services); err != nil {
		Fatal("error: %v", err)
	}
	for _, s := range services {
		if s.Name != name {
			continue
		}
		fmt.Printf("  %s\n", s.Name)
		fmt.Printf("    enabled: %s\n", boolOnOff(s.Enabled))
		fmt.Printf("    running: %s\n", boolOnOff(s.Running))
		if s.Masked {
			fmt.Printf("    masked: on\n")
		}
		desc := strings.TrimSpace(s.Description)
		if desc != "" {
			fmt.Printf("    description: %s\n", desc)
		}
		return
	}
	fmt.Fprintf(os.Stderr, "service %q not found\n", name)
	os.Exit(1)
}
