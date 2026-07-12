package commands

import (
	"encoding/json"
	"fmt"
	"os"

	"github.com/godbus/dbus/v5"
)

type pkgEntry struct {
	Name         string `json:"name"`
	Version      string `json:"version"`
	Architecture string `json:"architecture"`
	Description  string `json:"description"`
	Repository   string `json:"repository"`
}

func handlePackageSearch(conn *dbus.Conn, obj dbus.BusObject, args []string) {
	if len(args) < 1 {
		Fatal("usage: sysman package search <query>")
	}
	query := args[0]

	var raw string
	err := obj.Call(Iface+".SearchPackages", 0, query).Store(&raw)
	if err != nil {
		Fatal("error: %v", err)
	}
	var pkgs []pkgEntry
	if err := json.Unmarshal([]byte(raw), &pkgs); err != nil {
		Fatal("error: %v", err)
	}
	if len(pkgs) == 0 {
		fmt.Println("  no packages found")
		return
	}
	for _, p := range pkgs {
		desc := p.Description
		if desc == "" || desc == "common package (simulated)" {
			desc = "—"
		}
		fmt.Fprintf(os.Stdout, "  %-30s %-12s %s\n", p.Name, p.Version, desc)
	}
	fmt.Fprintf(os.Stderr, "\n  %d packages found\n", len(pkgs))
}
