package commands

import (
	"fmt"
	"os"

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
	fmt.Fprintln(os.Stderr, "  note: 'config set' is an alias for 'config file replace'")
	handleFileReplace(conn, obj, args)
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
