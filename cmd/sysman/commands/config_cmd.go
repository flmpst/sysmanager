package commands

import (
	"fmt"
	"os"
	"strings"

	"github.com/godbus/dbus/v5"
)

func handleFileReplace(conn *dbus.Conn, obj dbus.BusObject, args []string) {
	if len(args) < 2 {
		Fatal("usage: sysman config file replace <path> <content>")
	}
	path := args[0]
	content := args[1]
	params := fmt.Sprintf(`{"content":"%s","operation":"replace"}`, EscapeJSON(content))
	RunTx(obj, "modify_config", path, params,
		fmt.Sprintf("Will replace: %s (%d bytes)", path, len(content)))
}

func handleFileAppend(conn *dbus.Conn, obj dbus.BusObject, args []string) {
	if len(args) < 2 {
		Fatal("usage: sysman config file append <path> <content>")
	}
	path := args[0]
	content := args[1]
	params := fmt.Sprintf(`{"content":"%s","operation":"append"}`, EscapeJSON(content))
	RunTx(obj, "modify_config", path, params,
		fmt.Sprintf("Will append to: %s (%d bytes)", path, len(content)))
}

func handleFileRemoveLine(conn *dbus.Conn, obj dbus.BusObject, args []string) {
	if len(args) < 2 {
		Fatal("usage: sysman config file remove-line <path> <content>")
	}
	path := args[0]
	content := args[1]
	params := fmt.Sprintf(`{"content":"%s","operation":"remove"}`, EscapeJSON(content))
	RunTx(obj, "modify_config", path, params,
		fmt.Sprintf("Will remove lines matching %q from: %s", content, path))
}

func handleConfigSet(conn *dbus.Conn, obj dbus.BusObject, args []string) {
	if len(args) < 2 {
		Fatal("usage: sysman config set <path> <content>")
	}
	path := args[0]
	content := strings.Join(args[1:], " ")
	params := fmt.Sprintf(`{"content":"%s","operation":"replace"}`, EscapeJSON(content))
	RunTx(obj, "modify_config", path, params,
		fmt.Sprintf("Will replace: %s (%d bytes)", path, len(content)))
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
