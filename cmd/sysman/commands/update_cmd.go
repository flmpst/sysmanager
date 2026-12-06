package commands

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"strings"

	"github.com/godbus/dbus/v5"
)

type updateInfo struct {
	Name     string `json:"name"`
	Version  string `json:"version"`
	Arch     string `json:"arch,omitempty"`
	Severity string `json:"severity"`
	Category string `json:"category"`
	Summary  string `json:"summary,omitempty"`
}

func handleUpdate(conn *dbus.Conn, obj dbus.BusObject, args []string) {
	if rawPlan, err := os.ReadFile("/var/lib/fmpm/offline-plan.json"); err == nil {
		var plan struct {
			MaxImpact string            `json:"max_impact"`
			Packages  []json.RawMessage `json:"packages"`
		}
		_ = json.Unmarshal(rawPlan, &plan)
		fmt.Printf("  [notice] %d 个 FMPM v2 离线更新已就绪 (impact=%s)。\n", len(plan.Packages), plan.MaxImpact)
		fmt.Print("  是否立即预约下次进入 @sre 并重启完成更新？[y/N] ")
		ans, _ := bufio.NewReader(os.Stdin).ReadString('\n')
		if strings.EqualFold(strings.TrimSpace(ans), "y") {
			_ = exec.Command("bootctl", "set-oneshot", "sre.conf").Run()
			_ = exec.Command("systemctl", "reboot").Run()
			return
		}
	}
	if _, err := os.Stat("/run/fmpm/reboot-required"); err == nil {
		fmt.Println("  [notice] a system reboot is recommended to finish applying previous updates")
	}
	securityOnly := false
	for _, a := range args {
		if a == "--security-only" {
			securityOnly = true
		}
	}

	var raw string
	if err := withSpinner("Checking for updates...", func() error {
		return dbusCall(obj, "GetUpdates").Store(&raw)
	}); err != nil {
		Fatal("error: %v", err)
	}
	var updates []updateInfo
	if err := json.Unmarshal([]byte(raw), &updates); err != nil {
		Fatal("error: %v", err)
	}
	if len(updates) == 0 {
		fmt.Println("  system is up to date")
		return
	}

	var security, kernel, normal []updateInfo
	for _, u := range updates {
		switch u.Category {
		case "security":
			security = append(security, u)
		case "kernel":
			kernel = append(kernel, u)
		default:
			normal = append(normal, u)
		}
	}

	printGroup := func(title string, us []updateInfo) {
		if len(us) == 0 {
			return
		}
		fmt.Printf("  %s (%d):\n", title, len(us))
		for _, u := range us {
			sev := ""
			if u.Severity != "normal" {
				sev = " [" + u.Severity + "]"
			}
			fmt.Printf("    %-28s %s%s\n", u.Name, u.Version, sev)
		}
	}
	printGroup("security", security)
	printGroup("kernel", kernel)
	printGroup("normal", normal)

	var selected []updateInfo
	if securityOnly {
		selected = security
		if len(selected) == 0 {
			fmt.Println("\n  no security updates")
			return
		}
		fmt.Printf("\n  applying %d security update(s) only\n", len(selected))
	} else {
		selected = updates
		fmt.Printf("\n  %d update(s) total — a snapshot is taken automatically before commit\n", len(selected))
	}

	var actions []actionDef
	for _, u := range selected {
		actions = append(actions, actionDef{Type: "install", Target: u.Name, Params: "{}"})
	}
	if TxReason == "" {
		if securityOnly {
			TxReason = "security updates"
		} else {
			TxReason = "system update"
		}
	}
	RunMultiTx(obj, actions, fmt.Sprintf("Will update: %s", joinNames(selected)))
}

func joinNames(us []updateInfo) string {
	names := make([]string, 0, len(us))
	for _, u := range us {
		names = append(names, u.Name)
	}
	if len(names) > 8 {
		return strings.Join(names[:8], ", ") + fmt.Sprintf(" (+%d more)", len(names)-8)
	}
	return strings.Join(names, ", ")
}
