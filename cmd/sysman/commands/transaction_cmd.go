package commands

import (
	"fmt"

	"github.com/godbus/dbus/v5"
)

func txBegin(conn *dbus.Conn, obj dbus.BusObject, args []string) {
	var txID string
	err := dbusCall(obj, "BeginTransaction").Store(&txID)
	if err != nil {
		Fatal("error: %v", err)
	}
	fmt.Println(txID)
}

func txAdd(conn *dbus.Conn, obj dbus.BusObject, args []string) {
	if len(args) < 3 {
		Fatal("usage: sysman transaction add <tx_id> <type> <target> [params_json]")
	}
	paramsJSON := "{}"
	if len(args) >= 4 {
		paramsJSON = args[3]
	}
	err := dbusCall(obj, "AddActionWithParams", args[0], args[1], args[2], paramsJSON).Store()
	if err != nil {
		Fatal("error: %v", err)
	}
	fmt.Println("ok")
}

func txPreview(conn *dbus.Conn, obj dbus.BusObject, args []string) {
	if len(args) < 1 {
		Fatal("usage: sysman transaction preview <tx_id>")
	}
	var result string
	err := dbusCall(obj, "Preview", args[0]).Store(&result)
	if err != nil {
		Fatal("error: %v", err)
	}
	fmt.Println(PrettyJSON(result))
}

func txCommit(conn *dbus.Conn, obj dbus.BusObject, args []string) {
	if len(args) < 1 {
		Fatal("usage: sysman transaction commit <tx_id>")
	}
	err := dbusCall(obj, "Commit", args[0]).Store()
	if err != nil {
		Fatal("error: %v", err)
	}
	fmt.Println("ok")
}

func txRollback(conn *dbus.Conn, obj dbus.BusObject, args []string) {
	if len(args) < 1 {
		Fatal("usage: sysman transaction rollback <tx_id>")
	}
	err := dbusCall(obj, "Rollback", args[0]).Store()
	if err != nil {
		Fatal("error: %v", err)
	}
	fmt.Println("ok")
}

func txHistory(conn *dbus.Conn, obj dbus.BusObject, args []string) {
	var result string
	err := dbusCall(obj, "History").Store(&result)
	if err != nil {
		Fatal("error: %v", err)
	}
	fmt.Println(PrettyJSON(result))
}
