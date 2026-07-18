package commands

import (
	"encoding/json"
	"fmt"

	"github.com/godbus/dbus/v5"
)

func handleBootList(conn *dbus.Conn, obj dbus.BusObject, args []string) {
	var raw string
	if err := dbusCall(obj, "BootList").Store(&raw); err != nil {
		Fatal("error: %v", err)
	}
	var entries []struct {
		ID      string `json:"id"`
		Title   string `json:"title"`
		Linux   string `json:"linux"`
		Default bool   `json:"default"`
	}
	if err := json.Unmarshal([]byte(raw), &entries); err != nil {
		Fatal("error: %v", err)
	}
	if len(entries) == 0 {
		fmt.Println("  no boot entries found")
		return
	}
	for _, e := range entries {
		mark := "  "
		if e.Default {
			mark = "* "
		}
		fmt.Printf("  %s%-36s %s\n", mark, e.Title, e.ID)
	}
}

func handleBootSetDefault(once bool) func(*dbus.Conn, dbus.BusObject, []string) {
	return func(conn *dbus.Conn, obj dbus.BusObject, args []string) {
		if len(args) < 1 {
			usage := "sysman boot default <id>"
			if once {
				usage = "sysman boot once <id>"
			}
			Fatal("usage: %s", usage)
		}
		id := args[0]
		verb := "default"
		if once {
			verb = "next boot only"
		}
		if !Confirm(fmt.Sprintf("Set %s as %s?", id, verb)) {
			fmt.Println("cancelled")
			return
		}
		if err := dbusCall(obj, "BootSetDefault", id, once).Store(); err != nil {
			Fatal("error: %v", err)
		}
		fmt.Println("  ok")
	}
}
