package main

import (
	"encoding/json"
	"fmt"
	"os"

	"github.com/godbus/dbus/v5"
)

const (
	busName    = "org.flmp.SysManager"
	objectPath = "/org/flmp/SysManager"
	iface      = "org.flmp.SysManager"
)

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(1)
	}

	conn, err := dbus.ConnectSessionBus()
	if err != nil {
		fmt.Fprintf(os.Stderr, "dbus: %v\n", err)
		os.Exit(1)
	}
	defer conn.Close()

	obj := conn.Object(busName, objectPath)

	switch os.Args[1] {
	case "begin":
		callBegin(obj)
	case "add":
		callAdd(obj, os.Args[2:])
	case "preview":
		callPreview(obj, os.Args[2:])
	case "commit":
		callCommit(obj, os.Args[2:])
	case "rollback":
		callRollback(obj, os.Args[2:])
	case "history":
		callHistory(obj)
	default:
		usage()
		os.Exit(1)
	}
}

func usage() {
	fmt.Fprintf(os.Stderr, `Usage: sysman <command> [args]

Commands:
  begin                            Start a new transaction
  add <tx_id> <type> <target> [params]  Add action to a transaction
  preview <tx_id>                  Preview transaction changes
  commit <tx_id>                   Commit transaction
  rollback <tx_id>                 Rollback transaction
  history                          Show transaction history
`)
}

func callBegin(obj dbus.BusObject) {
	var txID string
	err := obj.Call(iface+".BeginTransaction", 0).Store(&txID)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
	fmt.Println(txID)
}

func callAdd(obj dbus.BusObject, args []string) {
	if len(args) < 3 {
		fmt.Fprintln(os.Stderr, "usage: sysman add <tx_id> <type> <target> [params_json]")
		os.Exit(1)
	}
	paramsJSON := "{}"
	if len(args) >= 4 {
		paramsJSON = args[3]
	}
	err := obj.Call(iface+".AddActionWithParams", 0, args[0], args[1], args[2], paramsJSON).Store()
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
	fmt.Println("ok")
}

func callPreview(obj dbus.BusObject, args []string) {
	if len(args) < 1 {
		fmt.Fprintln(os.Stderr, "usage: sysman preview <tx_id>")
		os.Exit(1)
	}
	var result string
	err := obj.Call(iface+".Preview", 0, args[0]).Store(&result)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
	fmt.Println(prettyJSON(result))
}

func callCommit(obj dbus.BusObject, args []string) {
	if len(args) < 1 {
		fmt.Fprintln(os.Stderr, "usage: sysman commit <tx_id>")
		os.Exit(1)
	}
	err := obj.Call(iface+".Commit", 0, args[0]).Store()
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
	fmt.Println("ok")
}

func callRollback(obj dbus.BusObject, args []string) {
	if len(args) < 1 {
		fmt.Fprintln(os.Stderr, "usage: sysman rollback <tx_id>")
		os.Exit(1)
	}
	err := obj.Call(iface+".Rollback", 0, args[0]).Store()
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
	fmt.Println("ok")
}

func callHistory(obj dbus.BusObject) {
	var result string
	err := obj.Call(iface+".History", 0).Store(&result)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
	fmt.Println(prettyJSON(result))
}

func prettyJSON(raw string) string {
	var v any
	if json.Unmarshal([]byte(raw), &v) == nil {
		if b, err := json.MarshalIndent(v, "", "  "); err == nil {
			return string(b)
		}
	}
	return raw
}
