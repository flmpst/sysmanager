package commands

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"github.com/godbus/dbus/v5"
)

const (
	BusName    = "org.flmp.SysManager"
	ObjectPath = "/org/flmp/SysManager"
	Iface      = "org.flmp.SysManager"
)

func RunTx(obj dbus.BusObject, actType, target, paramsJSON, title string) {
	var txID string
	err := obj.Call(Iface+".BeginTransaction", 0).Store(&txID)
	if err != nil {
		Fatal("error: %v", err)
	}

	err = obj.Call(Iface+".AddActionWithParams", 0, txID, actType, target, paramsJSON).Store()
	if err != nil {
		Fatal("error: %v", err)
	}

	fmt.Println(title)

	var preview string
	err = obj.Call(Iface+".Preview", 0, txID).Store(&preview)
	if err != nil {
		Fatal("error: %v", err)
	}
	fmt.Println(PrettyJSON(preview))

	if !Confirm("Continue?") {
		fmt.Println("cancelled")
		os.Exit(0)
	}

	err = obj.Call(Iface+".Commit", 0, txID).Store()
	if err != nil {
		Fatal("error: %v", err)
	}

	fmt.Println("done")
}

func runSimple(actType string) func(*dbus.Conn, dbus.BusObject, []string) {
	return func(conn *dbus.Conn, obj dbus.BusObject, args []string) {
		if len(args) < 1 {
			Fatal("usage: sysman %s <name>", actType)
		}
		RunTx(obj, actType, args[0], "{}", fmt.Sprintf("Will %s: %s", actType, args[0]))
	}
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

type diffEntry struct {
	Type      string `json:"type"`
	Component string `json:"component"`
	Key       string `json:"key"`
	Before    any    `json:"before,omitempty"`
	After     any    `json:"after,omitempty"`
}

type diffData struct {
	Entries []diffEntry `json:"entries"`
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
	for _, e := range d.Entries {
		icon := " "
		switch e.Type {
		case "added":
			icon = "+"
		case "removed":
			icon = "-"
		case "changed":
			icon = "~"
		}
		fmt.Fprintf(&b, "  %s %s/%s\n", icon, e.Component, e.Key)
		if e.Type == "changed" {
			b.WriteString(fmt.Sprintf("      before: %v\n", e.Before))
			b.WriteString(fmt.Sprintf("      after:  %v\n", e.After))
		}
	}
	return b.String()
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
