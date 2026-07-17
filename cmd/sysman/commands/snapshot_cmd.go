package commands

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/godbus/dbus/v5"
)

func handleSnapCreate(conn *dbus.Conn, obj dbus.BusObject, args []string) {
	desc := strings.Join(args, " ")
	if desc == "" {
		desc = "manual snapshot"
	}
	var id string
	err := dbusCall(obj, "CreateSnapshot", desc).Store(&id)
	if err != nil {
		Fatal("error: %v", err)
	}
	fmt.Printf("snapshot created: %s\n", id)
}

func handleSnapList(conn *dbus.Conn, obj dbus.BusObject, args []string) {
	var raw string
	err := dbusCall(obj, "ListSnapshots").Store(&raw)
	if err != nil {
		Fatal("error: %v", err)
	}
	type snap struct {
		ID          string `json:"id"`
		Description string `json:"description"`
		Subvol      string `json:"subvol"`
		CreatedAt   string `json:"created_at"`
		ReadOnly    bool   `json:"read_only"`
	}
	var snaps []snap
	if err := json.Unmarshal([]byte(raw), &snaps); err != nil {
		fmt.Println(raw)
		return
	}
	if len(snaps) == 0 {
		fmt.Println("  (no snapshots)")
		return
	}
	for _, s := range snaps {
		fmt.Printf("  %s  %s  %s\n", s.ID[:min(len(s.ID), 24)], s.CreatedAt, s.Description)
	}
}

func handleSnapInfo(conn *dbus.Conn, obj dbus.BusObject, args []string) {
	if len(args) < 1 {
		Fatal("usage: sysman snapshot info <id>")
	}
	var raw string
	err := dbusCall(obj, "GetSnapshotInfo", args[0]).Store(&raw)
	if err != nil {
		Fatal("error: %v", err)
	}
	fmt.Println(raw)
}

func handleSnapRollback(conn *dbus.Conn, obj dbus.BusObject, args []string) {
	if len(args) < 1 {
		Fatal("usage: sysman snapshot rollback <id>")
	}
	err := dbusCall(obj, "RollbackSnapshot", args[0]).Store()
	if err != nil {
		Fatal("error: %v", err)
	}
	fmt.Println("rolled back")
}

func handleSnapDelete(conn *dbus.Conn, obj dbus.BusObject, args []string) {
	if len(args) < 1 {
		Fatal("usage: sysman snapshot delete <id>")
	}
	err := dbusCall(obj, "DeleteSnapshot", args[0]).Store()
	if err != nil {
		Fatal("error: %v", err)
	}
	fmt.Println("deleted")
}
