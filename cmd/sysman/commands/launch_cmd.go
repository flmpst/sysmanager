package commands

import (
	"fmt"
	"os"

	"github.com/godbus/dbus/v5"
)

func handleDisplayOpen(conn *dbus.Conn, obj dbus.BusObject, args []string) {
	var cmd string
	err := dbusCall(obj, "LaunchModule", "display").Store(&cmd)
	if err != nil {
		Fatal("error: %v", err)
	}
	fmt.Fprintf(os.Stderr, "  launching: %s\n", cmd)
	fmt.Println(cmd)
}

func handleUserOpen(conn *dbus.Conn, obj dbus.BusObject, args []string) {
	var cmd string
	err := dbusCall(obj, "LaunchModule", "user").Store(&cmd)
	if err != nil {
		Fatal("error: %v", err)
	}
	fmt.Fprintf(os.Stderr, "  launching: %s\n", cmd)
	fmt.Println(cmd)
}
