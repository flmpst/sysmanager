package daemon

import (
	"archive/zip"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/flmpst/sysmanager/libsyscore/log"
	"github.com/flmpst/sysmanager/libsyscore/state"
)

// createDiagnosticBundle collects system state, logs, and transaction
// history into a zip file for bug reports, returning its path.
func (d *Daemon) createDiagnosticBundle() (string, error) {
	ts := time.Now().Format("20060102-150405")
	dir := filepath.Dir(resolveJournalPath(d.busMode))
	path := filepath.Join(dir, "sysmanager-report-"+ts+".zip")

	f, err := os.Create(path)
	if err != nil {
		return "", fmt.Errorf("create bundle: %w", err)
	}
	defer f.Close()

	zw := zip.NewWriter(f)
	add := func(name string, content []byte) {
		w, err := zw.Create(name)
		if err != nil {
			log.Warn("bundle add failed", "name", name, "err", err)
			return
		}
		w.Write(content)
	}
	addJSON := func(name string, v any) {
		b, err := json.MarshalIndent(v, "", "  ")
		if err != nil {
			log.Warn("bundle marshal failed", "name", name, "err", err)
			return
		}
		add(name, b)
	}
	addCmd := func(name string, cmdName string, args ...string) {
		out, err := exec.Command(cmdName, args...).CombinedOutput()
		if err != nil {
			add(name, []byte(fmt.Sprintf("command failed: %s %s: %v\n%s", cmdName, strings.Join(args, " "), err, out)))
			return
		}
		add(name, out)
	}

	// system status (same assembly as the SystemStatus DBus method)
	hw, err := d.hwBackend.Detect()
	if err != nil {
		hw = &state.HardwareState{}
	}
	addJSON("system-status.json", hw)

	if txs, txErr := d.manager.History(); txErr == nil {
		addJSON("transactions.json", txs)
	}
	if txState := d.manager.LastState(); txState != nil {
		addJSON("last-state.json", txState)
	}
	if snaps, snapErr := d.snapMgr.List(); snapErr == nil {
		addJSON("snapshots.json", snaps)
	}
	addJSON("diagnose.json", d.diagnoseAll())
	if svcs, svcErr := d.svcB.ListServices(); svcErr == nil {
		addJSON("services.json", svcs)
	}
	if data, readErr := os.ReadFile("/etc/os-release"); readErr == nil {
		add("os-release", data)
	}

	addCmd("dmesg.txt", "dmesg", "--ctime", "--level=err,warn")
	addCmd("journal-errors.txt", "journalctl", "-b", "-p", "err", "--no-pager", "-n", "200")
	addCmd("journal-sysmanager.txt", "journalctl", "-u", "sysmgr", "-b", "--no-pager", "-n", "500")
	addCmd("uname.txt", "uname", "-a")

	if err := zw.Close(); err != nil {
		return "", fmt.Errorf("finalize bundle: %w", err)
	}
	return path, nil
}
