package main

import (
	"flag"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"

	"codeberg.org/flmp/sysmanager/internal/daemon"
	"codeberg.org/flmp/sysmanager/libsyscore/log"
)

const serviceUnit = `[Unit]
Description=sysmanager daemon — transactional system management
Documentation=https://codeberg.org/flmp/sysmanager
After=network.target dbus.service
Wants=network.target dbus.service

[Service]
Type=dbus
BusName=org.flmp.SysManager
ExecStart=%s --system-bus
Restart=on-failure
RestartSec=5
TimeoutStopSec=30
StandardOutput=journal
StandardError=journal
CapabilityBoundingSet=CAP_SYS_ADMIN CAP_NET_ADMIN CAP_DAC_OVERRIDE
AmbientCapabilities=CAP_SYS_ADMIN CAP_NET_ADMIN CAP_DAC_OVERRIDE
NoNewPrivileges=yes
ProtectSystem=strict
ReadWritePaths=/var/lib/sysmanager /etc

[Install]
WantedBy=multi-user.target
`

func main() {
	systemBus := flag.Bool("system-bus", false, "Connect to system bus instead of session bus")
	simulate := flag.Bool("simulate", false, "Enable simulation mode for all backends (for testing)")
	logLevel := flag.String("log-level", "info", "Log level: error, warn, info, debug, trace")
	install := flag.Bool("install", false, "Install sysmgr as a systemd service")
	installRescue := flag.Bool("install-rescue", false, "Install a rescue boot entry (systemd-boot)")
	flag.Parse()

	if *installRescue {
		if err := installRescueEntry(); err != nil {
			fmt.Fprintf(os.Stderr, "sysmgr --install-rescue: %v\n", err)
			os.Exit(1)
		}
		return
	}

	if *install {
		binPath, err := os.Executable()
		if err != nil {
			fmt.Fprintf(os.Stderr, "sysmgr --install: %v\n", err)
			os.Exit(1)
		}
		binPath, _ = filepath.Abs(binPath)

		unit := fmt.Sprintf(serviceUnit, binPath)
		unitPath := "/etc/systemd/system/sysmgr.service"

		if err := os.WriteFile(unitPath, []byte(unit), 0644); err != nil {
			fmt.Fprintf(os.Stderr, "sysmgr --install: %v\n", err)
			os.Exit(1)
		}

		dbusPolicySrc := filepath.Join(filepath.Dir(binPath), "dist", "dbus-1", "system.d", "org.flmp.SysManager.conf")
		dbusPolicyDst := "/etc/dbus-1/system.d/org.flmp.SysManager.conf"
		if data, err := os.ReadFile(dbusPolicySrc); err == nil {
			if err := os.WriteFile(dbusPolicyDst, data, 0644); err != nil {
				fmt.Fprintf(os.Stderr, "sysmgr --install: write dbus policy: %v\n", err)
				os.Exit(1)
			}
		}

		polkitPolicySrc := filepath.Join(filepath.Dir(binPath), "dist", "polkit-1", "actions", "org.flmp.SysManager.policy")
		polkitPolicyDst := "/usr/share/polkit-1/actions/org.flmp.SysManager.policy"
		if data, err := os.ReadFile(polkitPolicySrc); err == nil {
			if err := os.WriteFile(polkitPolicyDst, data, 0644); err != nil {
				fmt.Fprintf(os.Stderr, "sysmgr --install: write polkit policy: %v\n", err)
				os.Exit(1)
			}
		}

		polkitRulesSrc := filepath.Join(filepath.Dir(binPath), "dist", "polkit-1", "rules.d", "50-sysmanager.rules")
		polkitRulesDst := "/etc/polkit-1/rules.d/50-sysmanager.rules"
		if data, err := os.ReadFile(polkitRulesSrc); err == nil {
			if err := os.WriteFile(polkitRulesDst, data, 0644); err != nil {
				fmt.Fprintf(os.Stderr, "sysmgr --install: write polkit rules: %v\n", err)
				os.Exit(1)
			}
		}

		for _, unit := range []string{"sysmgr-snapshot-daily.service", "sysmgr-snapshot-daily.timer"} {
			src := filepath.Join(filepath.Dir(binPath), "dist", "systemd", unit)
			if data, err := os.ReadFile(src); err == nil {
				if err := os.WriteFile(filepath.Join("/etc/systemd/system", unit), data, 0644); err != nil {
					fmt.Fprintf(os.Stderr, "sysmgr --install: write %s: %v\n", unit, err)
					os.Exit(1)
				}
			}
		}

		for _, cmd := range [][]string{
			{"systemctl", "daemon-reload"},
			{"systemctl", "enable", "--now", "sysmgr"},
			{"systemctl", "enable", "--now", "sysmgr-snapshot-daily.timer"},
		} {
			if out, err := exec.Command(cmd[0], cmd[1:]...).CombinedOutput(); err != nil {
				fmt.Fprintf(os.Stderr, "sysmgr --install: %s: %s\n", strings.Join(cmd, " "), strings.TrimSpace(string(out)))
				os.Exit(1)
			}
		}

		fmt.Println("sysmgr installed and started")
		return
	}

	log.Init(log.LevelFromName(*logLevel))

	mode := daemon.BusModeSession
	if *systemBus || os.Geteuid() == 0 {
		mode = daemon.BusModeSystem
	}

	if os.Geteuid() == 0 && !*systemBus {
		log.Info("running as root; using system bus (override with --system-bus=false)")
	}

	d, err := daemon.NewWithOptions(mode, *simulate)
	if err != nil {
		fmt.Fprintf(os.Stderr, "sysmgr: %v\n", err)
		os.Exit(1)
	}

	if err := d.Start(); err != nil {
		fmt.Fprintf(os.Stderr, "sysmgr: %v\n", err)
		os.Exit(1)
	}
	defer d.Stop()

	log.Info("sysmgr running", "pid", os.Getpid())
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, syscall.SIGINT, syscall.SIGTERM)
	<-sig
	log.Info("sysmgr shutting down")
}
