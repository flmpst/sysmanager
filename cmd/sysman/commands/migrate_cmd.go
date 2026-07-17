package commands

import (
	"encoding/json"
	"fmt"
	"os"
	"time"

	"github.com/godbus/dbus/v5"
)

type migrateFile struct {
	Version    int    `json:"version"`
	ExportedAt string `json:"exported_at"`
	Hostname   string `json:"hostname,omitempty"`
	Packages   []struct {
		Name    string `json:"name"`
		Version string `json:"version,omitempty"`
	} `json:"packages"`
	Configs []struct {
		Path    string `json:"path"`
		Content string `json:"content"`
	} `json:"configs,omitempty"`
}

func handleMigrateExport(conn *dbus.Conn, obj dbus.BusObject, args []string) {
	if len(args) < 1 {
		Fatal("usage: sysman migrate export <file> [--with-configs]")
	}
	out := args[0]
	withConfigs := len(args) > 1 && args[1] == "--with-configs"

	var mf migrateFile
	mf.Version = 1
	mf.ExportedAt = time.Now().Format(time.RFC3339)

	var statusRaw string
	if err := dbusCall(obj, "SystemStatus").Store(&statusRaw); err == nil {
		var hw struct {
			System struct {
				Hostname string `json:"hostname"`
			} `json:"system"`
		}
		if json.Unmarshal([]byte(statusRaw), &hw) == nil {
			mf.Hostname = hw.System.Hostname
		}
	}

	var pkgsRaw string
	if err := dbusCall(obj, "ListInstalledPackages").Store(&pkgsRaw); err != nil {
		Fatal("error: %v", err)
	}
	var pkgs []struct {
		Name    string `json:"name"`
		Version string `json:"version"`
	}
	json.Unmarshal([]byte(pkgsRaw), &pkgs)
	for _, p := range pkgs {
		mf.Packages = append(mf.Packages, struct {
			Name    string `json:"name"`
			Version string `json:"version,omitempty"`
		}{p.Name, p.Version})
	}

	if withConfigs {
		var histRaw string
		if err := dbusCall(obj, "History").Store(&histRaw); err == nil {
			var txs []rawTx
			json.Unmarshal([]byte(histRaw), &txs)
			seen := make(map[string]bool)
			for _, tx := range txs {
				for _, a := range tx.Actions {
					if a.Type != "modify_config" || seen[a.Target] {
						continue
					}
					seen[a.Target] = true
					var content string
					if err := obj.Call(Iface+".ReadConfig", 0, a.Target).Store(&content); err == nil && content != "" {
						mf.Configs = append(mf.Configs, struct {
							Path    string `json:"path"`
							Content string `json:"content"`
						}{a.Target, content})
					}
				}
			}
		}
	}

	data, err := json.MarshalIndent(mf, "", "  ")
	if err != nil {
		Fatal("error: %v", err)
	}
	if err := os.WriteFile(out, data, 0600); err != nil {
		Fatal("error: %v", err)
	}
	fmt.Printf("  exported %d packages", len(mf.Packages))
	if withConfigs {
		fmt.Printf(" and %d config files", len(mf.Configs))
	}
	fmt.Printf(" to %s\n", out)
}

func handleMigrateImport(conn *dbus.Conn, obj dbus.BusObject, args []string) {
	if len(args) < 1 {
		Fatal("usage: sysman migrate import <file>")
	}
	data, err := os.ReadFile(args[0])
	if err != nil {
		Fatal("error: %v", err)
	}
	var mf migrateFile
	if err := json.Unmarshal(data, &mf); err != nil {
		Fatal("error: invalid migrate file: %v", err)
	}
	if mf.Version != 1 {
		Fatal("error: unsupported migrate file version %d", mf.Version)
	}
	if len(mf.Packages) == 0 && len(mf.Configs) == 0 {
		fmt.Println("  nothing to import")
		return
	}

	fmt.Printf("  import from %s", args[0])
	if mf.Hostname != "" {
		fmt.Printf(" (exported on %s)", mf.Hostname)
	}
	fmt.Printf(":\n    %d packages, %d config files\n\n", len(mf.Packages), len(mf.Configs))

	var names []string
	for _, p := range mf.Packages {
		names = append(names, p.Name)
	}
	names = suggestNames(obj, names)

	var actions []actionDef
	for _, n := range names {
		actions = append(actions, actionDef{Type: "install", Target: n, Params: "{}"})
	}
	for _, c := range mf.Configs {
		params := configParams(c.Content, "replace", "")
		actions = append(actions, actionDef{Type: "modify_config", Target: c.Path, Params: params})
	}

	if TxReason == "" {
		TxReason = "migrate import from " + args[0]
	}
	RunMultiTx(obj, actions, fmt.Sprintf("Will import: %d packages, %d config files", len(names), len(mf.Configs)))
}
