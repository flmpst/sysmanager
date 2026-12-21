package daemon

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/flmpst/sysmanager/internal/backend/boot"
	"github.com/flmpst/sysmanager/internal/backend/container"
	"github.com/flmpst/sysmanager/internal/backend/packagekit"
	"github.com/flmpst/sysmanager/libsyscore/extension"
	"github.com/flmpst/sysmanager/libsyscore/log"
	"github.com/flmpst/sysmanager/libsyscore/restore"
	"github.com/flmpst/sysmanager/libsyscore/state"
	"github.com/flmpst/sysmanager/libsyscore/transaction"
	"github.com/godbus/dbus/v5"
)

type commitResult struct {
	Success    bool   `json:"success"`
	TxID       string `json:"transaction_id"`
	DurationMs int64  `json:"duration_ms"`
}

func (d *Daemon) BeginTransaction(sender dbus.Sender) (string, *dbus.Error) {
	if err := d.checkAuth(sender, "BeginTransaction", ""); err != nil {
		return "", err
	}
	tx, txErr := d.manager.Begin()
	if txErr != nil {
		return "", dbus.MakeFailedError(fmt.Errorf("begin: %w", txErr))
	}
	log.Info("transaction created", "id", tx.ID)
	d.logEvent(tx.ID, "TransactionCreated", "")
	return tx.ID, nil
}

func (d *Daemon) AddAction(sender dbus.Sender, txID, actionType, target, paramsJSON string) *dbus.Error {
	if err := d.checkAuthDetails(sender, "AddAction", target, map[string]string{"action_type": actionType}); err != nil {
		return err
	}
	tx, txErr := d.manager.Get(txID)
	if txErr != nil {
		return dbus.MakeFailedError(fmt.Errorf("get tx: %w", txErr))
	}
	var params map[string]string
	if paramsJSON != "" {
		if err := json.Unmarshal([]byte(paramsJSON), &params); err != nil {
			return dbus.MakeFailedError(fmt.Errorf("invalid params json: %w", err))
		}
	}
	act := transaction.Action{
		Type:   transaction.ActionType(actionType),
		Target: target,
		Params: params,
	}
	if txErr := d.manager.AddAction(tx, act); txErr != nil {
		log.Warn("add action failed", "tx_id", txID, "action", actionType, "target", target, "err", txErr)
		return dbus.MakeFailedError(fmt.Errorf("add action: %w", txErr))
	}
	log.Info("action added", "tx_id", txID, "action", actionType, "target", target)
	payload, _ := json.Marshal(map[string]string{"type": actionType, "target": target})
	d.logEvent(txID, "ActionAdded", string(payload))
	return nil
}

func (d *Daemon) Preview(sender dbus.Sender, txID string) (string, *dbus.Error) {
	if err := d.checkAuth(sender, "Preview", ""); err != nil {
		return "", err
	}
	tx, txErr := d.manager.Get(txID)
	if txErr != nil {
		return "", dbus.MakeFailedError(fmt.Errorf("get tx: %w", txErr))
	}
	diff, txErr := d.manager.Preview(tx)
	if txErr != nil {
		return "", dbus.MakeFailedError(fmt.Errorf("preview: %w", txErr))
	}
	log.Debug("preview generated", "tx_id", txID, "changes", len(diff.Entries))
	d.logEvent(txID, "PreviewGenerated", "")
	return diff.JSON(), nil
}

func (d *Daemon) Commit(sender dbus.Sender, txID string) (string, *dbus.Error) {
	if err := d.checkAuth(sender, "Commit", ""); err != nil {
		return "", err
	}
	tx, txErr := d.manager.Get(txID)
	if txErr != nil {
		return "", dbus.MakeFailedError(fmt.Errorf("get tx: %w", txErr))
	}
	log.Info("commit started", "tx_id", txID)
	d.logEvent(txID, "CommitStarted", "")
	start := time.Now()
	d.autoSnapshot(txID)
	if txErr := d.manager.Commit(tx); txErr != nil {
		log.Warn("commit failed", "tx_id", txID, "err", txErr)
		payload, _ := json.Marshal(map[string]string{"error": txErr.Error()})
		d.logEvent(txID, "CommitFailed", string(payload))
		return "", dbus.MakeFailedError(fmt.Errorf("commit: %w", txErr))
	}
	duration := time.Since(start).Milliseconds()
	res := commitResult{
		Success:    true,
		TxID:       txID,
		DurationMs: duration,
	}
	b, jErr := json.MarshalIndent(res, "", "  ")
	if jErr != nil {
		return "", dbus.MakeFailedError(fmt.Errorf("json: %w", jErr))
	}
	log.Info("commit finished", "tx_id", txID, "duration_ms", duration)
	d.logEvent(txID, "CommitFinished", string(b))
	return string(b), nil
}

func (d *Daemon) Rollback(sender dbus.Sender, txID string) *dbus.Error {
	if err := d.checkAuth(sender, "Rollback", ""); err != nil {
		return err
	}
	tx, txErr := d.manager.Get(txID)
	if txErr != nil {
		return dbus.MakeFailedError(fmt.Errorf("get tx: %w", txErr))
	}
	log.Info("rollback started", "tx_id", txID)
	d.logEvent(txID, "RollbackStarted", "")
	if txErr := d.manager.Rollback(tx); txErr != nil {
		log.Warn("rollback failed", "tx_id", txID, "err", txErr)
		payload, _ := json.Marshal(map[string]string{"error": txErr.Error()})
		d.logEvent(txID, "RollbackFailed", string(payload))
		return dbus.MakeFailedError(fmt.Errorf("rollback: %w", txErr))
	}
	log.Info("rollback finished", "tx_id", txID, "result", "success")
	d.logEvent(txID, "RollbackFinished", `{"result":"success"}`)
	return nil
}

func (d *Daemon) DaemonReload(sender dbus.Sender) *dbus.Error {
	if err := d.checkAuth(sender, "DaemonReload", ""); err != nil {
		return err
	}
	d.svcB.DaemonReload()
	return nil
}

func (d *Daemon) ListServices(sender dbus.Sender) (string, *dbus.Error) {
	if err := d.checkAuth(sender, "ListServices", ""); err != nil {
		return "", err
	}
	services, err := d.svcB.ListServices()
	if err != nil {
		return "", dbus.MakeFailedError(fmt.Errorf("list services: %w", err))
	}
	if services == nil {
		services = []state.ServiceState{}
	}

	// merge in service state from committed transactions
	txState := d.manager.LastState()
	if txState != nil {
		seen := make(map[string]int)
		for i, s := range services {
			seen[s.Name] = i
		}
		for name, ss := range txState.Services {
			if idx, ok := seen[name]; ok {
				services[idx] = ss
			} else {
				services = append(services, ss)
			}
		}
	}

	b, jErr := json.Marshal(services)
	if jErr != nil {
		return "", dbus.MakeFailedError(fmt.Errorf("json: %w", jErr))
	}
	log.Debug("listed services", "count", len(services))
	return string(b), nil
}

func (d *Daemon) ReadConfig(sender dbus.Sender, path string) (string, *dbus.Error) {
	if err := d.checkAuth(sender, "ReadConfig", path); err != nil {
		return "", err
	}
	content, err := d.configB.ReadConfig(path)
	if err != nil {
		return "", dbus.MakeFailedError(fmt.Errorf("read config: %w", err))
	}
	log.Debug("read config", "path", path, "bytes", len(content))
	return content, nil
}

func (d *Daemon) SearchPackages(sender dbus.Sender, query string) (string, *dbus.Error) {
	if err := d.checkAuth(sender, "SearchPackages", ""); err != nil {
		return "", err
	}
	if query == "" {
		return "[]", nil
	}
	pkgs, err := d.pkB.SearchPackages(query)
	if err != nil {
		return "", dbus.MakeFailedError(fmt.Errorf("search packages: %w", err))
	}
	b, jErr := json.Marshal(pkgs)
	if jErr != nil {
		return "", dbus.MakeFailedError(fmt.Errorf("json: %w", jErr))
	}
	log.Debug("searched packages", "query", query, "hits", len(pkgs))
	return string(b), nil
}

func (d *Daemon) CancelTransaction(sender dbus.Sender, txID string) *dbus.Error {
	if err := d.checkAuth(sender, "CancelTransaction", ""); err != nil {
		return err
	}
	tx, txErr := d.manager.Get(txID)
	if txErr != nil {
		return dbus.MakeFailedError(fmt.Errorf("get tx: %w", txErr))
	}
	if txErr := d.manager.Cancel(tx); txErr != nil {
		return dbus.MakeFailedError(fmt.Errorf("cancel: %w", txErr))
	}
	log.Info("transaction cancelled", "id", txID)
	d.logEvent(txID, "TransactionCancelled", "")
	return nil
}

func (d *Daemon) SetReason(sender dbus.Sender, txID, reason string) *dbus.Error {
	if err := d.checkAuth(sender, "SetReason", ""); err != nil {
		return err
	}
	tx, txErr := d.manager.Get(txID)
	if txErr != nil {
		return dbus.MakeFailedError(fmt.Errorf("get tx: %w", txErr))
	}
	if txErr := d.manager.SetReason(tx, reason); txErr != nil {
		return dbus.MakeFailedError(fmt.Errorf("set reason: %w", txErr))
	}
	return nil
}

func (d *Daemon) SuggestPackage(sender dbus.Sender, name string) (string, bool, *dbus.Error) {
	if err := d.checkAuth(sender, "SuggestPackage", name); err != nil {
		return "", false, err
	}
	suggestions := d.pkB.SuggestPackages(name)
	if suggestions == nil {
		if d.pkB.IsKnown(name) {
			return "[]", true, nil // exact match — known
		}
		return "[]", false, nil // not known, no suggestions
	}
	b, jErr := json.Marshal(suggestions)
	if jErr != nil {
		return "", false, dbus.MakeFailedError(fmt.Errorf("json: %w", jErr))
	}
	log.Debug("suggest package", "input", name, "hits", len(suggestions))
	return string(b), true, nil
}

func (d *Daemon) CreateSnapshot(sender dbus.Sender, description string) (string, *dbus.Error) {
	if err := d.checkAuth(sender, "CreateSnapshot", ""); err != nil {
		return "", err
	}
	snap, err := d.snapMgr.Create("/", description)
	if err != nil {
		return "", dbus.MakeFailedError(fmt.Errorf("create snapshot: %w", err))
	}
	log.Info("snapshot created", "id", snap.ID, "desc", snap.Description)
	return snap.ID, nil
}

func (d *Daemon) ListSnapshots(sender dbus.Sender) (string, *dbus.Error) {
	if err := d.checkAuth(sender, "ListSnapshots", ""); err != nil {
		return "", err
	}
	snaps, err := d.snapMgr.List()
	if err != nil {
		return "", dbus.MakeFailedError(fmt.Errorf("list snapshots: %w", err))
	}
	if snaps == nil {
		snaps = []restore.Snapshot{}
	}
	b, jErr := json.MarshalIndent(snaps, "", "  ")
	if jErr != nil {
		return "", dbus.MakeFailedError(fmt.Errorf("json: %w", jErr))
	}
	return string(b), nil
}

func (d *Daemon) RollbackSnapshot(sender dbus.Sender, id string) *dbus.Error {
	if err := d.checkAuth(sender, "RollbackSnapshot", id); err != nil {
		return err
	}
	if err := d.snapMgr.Rollback(id); err != nil {
		return dbus.MakeFailedError(fmt.Errorf("rollback snapshot: %w", err))
	}
	log.Info("snapshot rolled back", "id", id)
	return nil
}

func (d *Daemon) DeleteSnapshot(sender dbus.Sender, id string) *dbus.Error {
	if err := d.checkAuth(sender, "DeleteSnapshot", id); err != nil {
		return err
	}
	if err := d.snapMgr.Delete(id); err != nil {
		return dbus.MakeFailedError(fmt.Errorf("delete snapshot: %w", err))
	}
	log.Info("snapshot deleted", "id", id)
	return nil
}

func (d *Daemon) PackageInfo(sender dbus.Sender, name string) (string, *dbus.Error) {
	if err := d.checkAuth(sender, "PackageInfo", name); err != nil {
		return "", err
	}
	info, err := d.pkB.PackageInfo(name)
	if err != nil {
		return "", dbus.MakeFailedError(fmt.Errorf("package info: %w", err))
	}
	b, jErr := json.MarshalIndent(info, "", "  ")
	if jErr != nil {
		return "", dbus.MakeFailedError(fmt.Errorf("json: %w", jErr))
	}
	return string(b), nil
}

func (d *Daemon) ListInstalledPackages(sender dbus.Sender) (string, *dbus.Error) {
	if err := d.checkAuth(sender, "ListInstalledPackages", ""); err != nil {
		return "", err
	}
	txState := d.manager.LastState()
	if txState == nil || len(txState.Packages) == 0 {
		return "[]", nil
	}
	// merge versions from fmpm if available
	type pkgInfo struct {
		Name    string `json:"name"`
		Version string `json:"version"`
	}
	installed := make([]pkgInfo, 0, len(txState.Packages))
	for name, ps := range txState.Packages {
		info := pkgInfo{Name: name, Version: ps.Version}
		if rp, err := d.pkB.PackageInfo(name); err == nil && rp.Version != "—" {
			info.Version = rp.Version
		}
		installed = append(installed, info)
	}
	b, jErr := json.MarshalIndent(installed, "", "  ")
	if jErr != nil {
		return "", dbus.MakeFailedError(fmt.Errorf("json: %w", jErr))
	}
	return string(b), nil
}

func (d *Daemon) SystemStatus(sender dbus.Sender) (string, *dbus.Error) {
	if err := d.checkAuth(sender, "SystemStatus", ""); err != nil {
		return "", err
	}
	hw, err := d.hwBackend.Detect()
	if err != nil {
		hw = &state.HardwareState{}
	}
	txState := d.manager.LastState()
	if txState != nil {
		hw2 := txState.Hardware
		if hw2.System.Hostname != "" {
			hw.System = hw2.System
		}
		if len(hw2.GPU) > 0 {
			hw.GPU = hw2.GPU
		}
		if len(hw2.Network) > 0 {
			hw.Network = hw2.Network
		}
		if len(hw2.Audio) > 0 {
			hw.Audio = hw2.Audio
		}
		if hw2.CPU != nil {
			hw.CPU = hw2.CPU
		}
		if hw2.Memory != nil {
			hw.Memory = hw2.Memory
		}
		if len(hw2.Filesystems) > 0 {
			hw.Filesystems = hw2.Filesystems
		}
	}
	b, jErr := json.MarshalIndent(hw, "", "  ")
	if jErr != nil {
		return "", dbus.MakeFailedError(fmt.Errorf("json: %w", jErr))
	}
	return string(b), nil
}

func (d *Daemon) GetTransaction(sender dbus.Sender, txID string) (string, *dbus.Error) {
	if err := d.checkAuth(sender, "GetTransaction", txID); err != nil {
		return "", err
	}
	tx, txErr := d.manager.Get(txID)
	if txErr != nil {
		return "", dbus.MakeFailedError(fmt.Errorf("get tx: %w", txErr))
	}
	b, jErr := json.MarshalIndent(tx, "", "  ")
	if jErr != nil {
		return "", dbus.MakeFailedError(fmt.Errorf("json: %w", jErr))
	}
	return string(b), nil
}

// DiffTransaction returns the state diff a committed (or pending)
// transaction produced / would produce, in the same schema as Preview.
func (d *Daemon) DiffTransaction(sender dbus.Sender, txID string) (string, *dbus.Error) {
	if err := d.checkAuth(sender, "DiffTransaction", txID); err != nil {
		return "", err
	}
	tx, txErr := d.manager.Get(txID)
	if txErr != nil {
		return "", dbus.MakeFailedError(fmt.Errorf("get tx: %w", txErr))
	}
	if tx.StateBefore == nil || tx.StateAfter == nil {
		return `{"entries":[]}`, nil
	}
	diff := tx.StateBefore.Diff(tx.StateAfter)
	return diff.JSON(), nil
}

func (d *Daemon) GetSnapshotInfo(sender dbus.Sender, id string) (string, *dbus.Error) {
	// delegate to ListSnapshots and filter — restore.Manager has no GetSnapshot by ID
	if err := d.checkAuth(sender, "GetSnapshotInfo", id); err != nil {
		return "", err
	}
	snaps, err := d.snapMgr.List()
	if err != nil {
		return "", dbus.MakeFailedError(fmt.Errorf("list snapshots: %w", err))
	}
	for _, s := range snaps {
		if s.ID == id {
			b, jErr := json.MarshalIndent(s, "", "  ")
			if jErr != nil {
				return "", dbus.MakeFailedError(fmt.Errorf("json: %w", jErr))
			}
			return string(b), nil
		}
	}
	return "", dbus.MakeFailedError(fmt.Errorf("snapshot %s not found", id))
}

func (d *Daemon) History(sender dbus.Sender) (string, *dbus.Error) {
	if err := d.checkAuth(sender, "History", ""); err != nil {
		return "", err
	}
	txs, txErr := d.manager.History()
	if txErr != nil {
		return "", dbus.MakeFailedError(fmt.Errorf("history: %w", txErr))
	}
	if txs == nil {
		txs = []*transaction.Transaction{}
	}
	b, jErr := json.MarshalIndent(txs, "", "  ")
	if jErr != nil {
		return "", dbus.MakeFailedError(fmt.Errorf("json: %w", jErr))
	}
	log.Debug("history queried", "count", len(txs))
	return string(b), nil
}

func (d *Daemon) RepoList(sender dbus.Sender) (string, *dbus.Error) {
	if err := d.checkAuth(sender, "RepoList", ""); err != nil {
		return "", err
	}
	raw, err := d.fmpmB.RepoList()
	if err != nil {
		return "", dbus.MakeFailedError(fmt.Errorf("repo list: %w", err))
	}
	return raw, nil
}

func (d *Daemon) RepoAdd(sender dbus.Sender, name, url string, priority int32) *dbus.Error {
	if err := d.checkAuth(sender, "RepoAdd", name); err != nil {
		return err
	}
	if err := d.fmpmB.RepoAdd(name, url, int(priority)); err != nil {
		return dbus.MakeFailedError(fmt.Errorf("repo add: %w", err))
	}
	log.Info("repo added", "name", name, "url", url, "priority", priority)
	return nil
}

func (d *Daemon) RepoRemove(sender dbus.Sender, name string) *dbus.Error {
	if err := d.checkAuth(sender, "RepoRemove", name); err != nil {
		return err
	}
	if err := d.fmpmB.RepoRemove(name); err != nil {
		return dbus.MakeFailedError(fmt.Errorf("repo remove: %w", err))
	}
	log.Info("repo removed", "name", name)
	return nil
}

func (d *Daemon) RepoSync(sender dbus.Sender) *dbus.Error {
	if err := d.checkAuth(sender, "RepoSync", ""); err != nil {
		return err
	}
	if err := d.fmpmB.RepoSync(); err != nil {
		return dbus.MakeFailedError(fmt.Errorf("repo sync: %w", err))
	}
	log.Info("repos synced")
	return nil
}

func (d *Daemon) Diagnose(sender dbus.Sender) (string, *dbus.Error) {
	if err := d.checkAuth(sender, "Diagnose", ""); err != nil {
		return "", err
	}
	problems := d.diagnoseAll()
	if problems == nil {
		problems = []extension.Problem{}
	}
	b, jErr := json.MarshalIndent(problems, "", "  ")
	if jErr != nil {
		return "", dbus.MakeFailedError(fmt.Errorf("json: %w", jErr))
	}
	return string(b), nil
}

func (d *Daemon) diagnoseAll() []extension.Problem {
	var problems []extension.Problem
	for _, mod := range d.modules {
		problems = append(problems, mod.Diagnose()...)
	}
	// daemon-level checks
	if d.journal == nil {
		problems = append(problems, extension.Problem{
			ModuleID: "core", Severity: "error",
			Title: "transaction journal is not available",
		})
	}
	if d.snapMgr != nil {
		if free := d.snapMgr.FreeSpace(); free >= 0 && free < 1<<30 {
			problems = append(problems, extension.Problem{
				ModuleID: "snapshot", Severity: "warning",
				Title:   "snapshots filesystem is critically low on space",
				Detail:  fmt.Sprintf("%d MiB free", free/(1<<20)),
				FixHint: "delete old snapshots or enlarge the partition",
			})
		}
	}
	problems = append(problems, diagnoseSMART()...)
	return problems
}

// diagnoseSMART checks disk health via smartctl when available.
func diagnoseSMART() []extension.Problem {
	if _, err := exec.LookPath("smartctl"); err != nil {
		return nil
	}
	var problems []extension.Problem
	out, err := exec.Command("smartctl", "--scan").Output()
	if err != nil {
		return nil
	}
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		fields := strings.Fields(line)
		if len(fields) == 0 {
			continue
		}
		dev := fields[0]
		h, err := exec.Command("smartctl", "-H", dev).CombinedOutput()
		if err != nil {
			// exit status bit 2 = SMART error reported
			problems = append(problems, extension.Problem{
				ModuleID: "storage", Severity: "error",
				Title:   fmt.Sprintf("SMART health failure on %s", dev),
				Detail:  smartSummary(string(h)),
				FixHint: "back up data and replace the drive (smartctl -a " + dev + ")",
			})
		}
	}
	return problems
}

func smartSummary(out string) string {
	for _, line := range strings.Split(out, "\n") {
		if strings.Contains(line, "overall-health") {
			parts := strings.SplitN(line, ":", 2)
			if len(parts) == 2 {
				return strings.TrimSpace(parts[1])
			}
		}
	}
	return ""
}

func (d *Daemon) CreateDiagnosticBundle(sender dbus.Sender) (string, *dbus.Error) {
	if err := d.checkAuth(sender, "CreateDiagnosticBundle", ""); err != nil {
		return "", err
	}
	path, err := d.createDiagnosticBundle()
	if err != nil {
		return "", dbus.MakeFailedError(err)
	}
	log.Info("diagnostic bundle created", "path", path)
	return path, nil
}

func (d *Daemon) NetworkStatus(sender dbus.Sender) (string, *dbus.Error) {
	if err := d.checkAuth(sender, "NetworkStatus", ""); err != nil {
		return "", err
	}
	st, err := d.netClient.Status()
	if err != nil {
		return "", dbus.MakeFailedError(err)
	}
	b, jErr := json.MarshalIndent(st, "", "  ")
	if jErr != nil {
		return "", dbus.MakeFailedError(fmt.Errorf("json: %w", jErr))
	}
	return string(b), nil
}

func (d *Daemon) NetworkWifiPower(sender dbus.Sender, enable bool) *dbus.Error {
	if err := d.checkAuth(sender, "NetworkWifiPower", ""); err != nil {
		return err
	}
	if err := d.netClient.SetWifiPower(enable); err != nil {
		return dbus.MakeFailedError(err)
	}
	log.Info("wifi power changed", "enabled", enable)
	return nil
}

func (d *Daemon) NetworkScan(sender dbus.Sender) *dbus.Error {
	if err := d.checkAuth(sender, "NetworkScan", ""); err != nil {
		return err
	}
	if err := d.netClient.Scan(); err != nil {
		return dbus.MakeFailedError(err)
	}
	log.Info("wifi scan requested")
	return nil
}

func (d *Daemon) BootTime(sender dbus.Sender) (string, *dbus.Error) {
	if err := d.checkAuth(sender, "BootTime", ""); err != nil {
		return "", err
	}
	type bootInfo struct {
		Summary       string `json:"summary"`
		CriticalChain string `json:"critical_chain"`
		Blame         string `json:"blame"`
	}
	var info bootInfo
	if out, err := exec.Command("systemd-analyze").Output(); err == nil {
		info.Summary = strings.TrimSpace(string(out))
	}
	if out, err := exec.Command("systemd-analyze", "critical-chain").Output(); err == nil {
		info.CriticalChain = strings.TrimSpace(string(out))
	}
	if out, err := exec.Command("systemd-analyze", "blame").Output(); err == nil {
		lines := strings.Split(strings.TrimSpace(string(out)), "\n")
		if len(lines) > 15 {
			lines = lines[:15]
		}
		info.Blame = strings.Join(lines, "\n")
	}
	if info.Summary == "" && info.CriticalChain == "" && info.Blame == "" {
		return "", dbus.MakeFailedError(fmt.Errorf("systemd-analyze not available"))
	}
	b, jErr := json.MarshalIndent(info, "", "  ")
	if jErr != nil {
		return "", dbus.MakeFailedError(fmt.Errorf("json: %w", jErr))
	}
	return string(b), nil
}

func (d *Daemon) SystemDigest(sender dbus.Sender) (string, *dbus.Error) {
	if err := d.checkAuth(sender, "SystemDigest", ""); err != nil {
		return "", err
	}

	type digest struct {
		PeriodDays      int      `json:"period_days"`
		UptimeHours     float64  `json:"uptime_hours"`
		Committed       int      `json:"committed"`
		RolledBack      int      `json:"rolled_back"`
		Failed          int      `json:"failed"`
		Cancelled       int      `json:"cancelled"`
		Installs        int      `json:"installs"`
		Removals        int      `json:"removals"`
		Snapshots       int      `json:"snapshots"`
		AutoSnapshots   int      `json:"auto_snapshots"`
		SnapFreeBytes   int64    `json:"snap_free_bytes,omitempty"`
		Anomalies       []string `json:"anomalies,omitempty"`
	}

	dg := digest{PeriodDays: 7, Anomalies: []string{}}
	cutoff := time.Now().Add(-time.Duration(dg.PeriodDays) * 24 * time.Hour)

	if data, err := os.ReadFile("/proc/uptime"); err == nil {
		var up float64
		if _, err := fmt.Sscanf(string(data), "%f", &up); err == nil {
			dg.UptimeHours = float64(int(up/360) ) / 10
		}
	}

	txs, txErr := d.manager.History()
	if txErr == nil {
		for _, tx := range txs {
			if tx.CreatedAt.Before(cutoff) {
				continue
			}
			switch tx.Status {
			case transaction.StatusCommitted:
				dg.Committed++
			case transaction.StatusRolledBack:
				dg.RolledBack++
			case transaction.StatusFailed:
				dg.Failed++
			case transaction.StatusCancelled:
				dg.Cancelled++
			}
			for _, a := range tx.Actions {
				switch a.Type {
				case transaction.ActionInstall:
					dg.Installs++
				case transaction.ActionRemove:
					dg.Removals++
				}
			}
		}
	}
	if dg.Failed > 0 {
		dg.Anomalies = append(dg.Anomalies, fmt.Sprintf("%d transaction(s) failed in the last %d days", dg.Failed, dg.PeriodDays))
	}
	if dg.RolledBack > 0 {
		dg.Anomalies = append(dg.Anomalies, fmt.Sprintf("%d rollback(s) performed in the last %d days", dg.RolledBack, dg.PeriodDays))
	}

	if d.snapMgr != nil {
		if snaps, err := d.snapMgr.List(); err == nil {
			dg.Snapshots = len(snaps)
			for _, s := range snaps {
				if s.Auto {
					dg.AutoSnapshots++
				}
			}
		}
		if free := d.snapMgr.FreeSpace(); free >= 0 {
			dg.SnapFreeBytes = free
			if free < 1<<30 {
				dg.Anomalies = append(dg.Anomalies, fmt.Sprintf("snapshots filesystem critically low: %d MiB free", free/(1<<20)))
			}
		}
	}

	b, jErr := json.MarshalIndent(dg, "", "  ")
	if jErr != nil {
		return "", dbus.MakeFailedError(fmt.Errorf("json: %w", jErr))
	}
	return string(b), nil
}

func (d *Daemon) GetUpdates(sender dbus.Sender) (string, *dbus.Error) {
	if err := d.checkAuth(sender, "GetUpdates", ""); err != nil {
		return "", err
	}
	updates, err := d.pkB.GetUpdates()
	if err != nil {
		return "", dbus.MakeFailedError(fmt.Errorf("get updates: %w", err))
	}
	if updates == nil {
		updates = []packagekit.UpdateInfo{}
	}
	b, jErr := json.MarshalIndent(updates, "", "  ")
	if jErr != nil {
		return "", dbus.MakeFailedError(fmt.Errorf("json: %w", jErr))
	}
	return string(b), nil
}

func (d *Daemon) ListContainers(sender dbus.Sender) (string, *dbus.Error) {
	if err := d.checkAuth(sender, "ListContainers", ""); err != nil {
		return "", err
	}
	cts, err := d.ctClient.List()
	if err != nil {
		return "", dbus.MakeFailedError(err)
	}
	if cts == nil {
		cts = []container.Container{}
	}
	b, jErr := json.MarshalIndent(cts, "", "  ")
	if jErr != nil {
		return "", dbus.MakeFailedError(fmt.Errorf("json: %w", jErr))
	}
	return string(b), nil
}

func (d *Daemon) PackageDetails(sender dbus.Sender, name string) (string, *dbus.Error) {
	if err := d.checkAuth(sender, "PackageDetails", name); err != nil {
		return "", err
	}
	details, err := d.pkB.PackageDetails(name)
	if err != nil {
		return "", dbus.MakeFailedError(fmt.Errorf("package details: %w", err))
	}
	b, jErr := json.MarshalIndent(details, "", "  ")
	if jErr != nil {
		return "", dbus.MakeFailedError(fmt.Errorf("json: %w", jErr))
	}
	return string(b), nil
}

func (d *Daemon) PurgeHistory(sender dbus.Sender, olderThanDays int32) (int64, *dbus.Error) {
	if err := d.checkAuth(sender, "PurgeHistory", ""); err != nil {
		return 0, err
	}
	if olderThanDays < 1 {
		return 0, dbus.MakeFailedError(fmt.Errorf("purge: days must be >= 1"))
	}
	n, err := d.manager.PurgeBefore(time.Duration(olderThanDays) * 24 * time.Hour)
	if err != nil {
		return 0, dbus.MakeFailedError(fmt.Errorf("purge: %w", err))
	}
	log.Info("history purged", "deleted", n, "older_than_days", olderThanDays)
	return n, nil
}

func (d *Daemon) BootList(sender dbus.Sender) (string, *dbus.Error) {
	if err := d.checkAuth(sender, "BootList", ""); err != nil {
		return "", err
	}
	entries, err := d.bootClient.List()
	if err != nil {
		return "", dbus.MakeFailedError(err)
	}
	if entries == nil {
		entries = []boot.Entry{}
	}
	b, jErr := json.MarshalIndent(entries, "", "  ")
	if jErr != nil {
		return "", dbus.MakeFailedError(fmt.Errorf("json: %w", jErr))
	}
	return string(b), nil
}

func (d *Daemon) BootSetDefault(sender dbus.Sender, id string, once bool) *dbus.Error {
	if err := d.checkAuth(sender, "BootSetDefault", id); err != nil {
		return err
	}
	if err := d.bootClient.SetDefault(id, once); err != nil {
		return dbus.MakeFailedError(err)
	}
	log.Info("boot default changed", "id", id, "once", once)
	return nil
}

var launchModules = map[string]string{
	"display":          "kcmshell6 kcm_kscreen",
	"display_fallback": "gnome-control-center display",
	"user":             "systemsettings kcm_users",
	"user_fallback":    "gnome-control-center user-accounts",
	"boot":             "kcmshell6 kcm_splash_screen",
	"boot_fallback":    "gnome-control-center boot",
	"network":          "kcmshell6 kcm_networkmanagement",
	"network_fallback": "gnome-control-center network",
}

func (d *Daemon) LaunchModule(sender dbus.Sender, name string) (string, *dbus.Error) {
	if err := d.checkAuth(sender, "LaunchModule", name); err != nil {
		return "", err
	}
	if cmd, ok := launchModules[name]; ok {
		log.Info("launch module", "module", name, "command", cmd)
		return cmd, nil
	}
	if cmd, ok := launchModules[name+"_fallback"]; ok {
		return cmd, nil
	}
	return "", dbus.MakeFailedError(fmt.Errorf("unknown module: %s", name))
}

func (d *Daemon) CreateService(sender dbus.Sender, name, content string) *dbus.Error {
	if err := d.checkAuth(sender, "CreateService", name); err != nil {
		return err
	}

	tx, txErr := d.manager.Begin()
	if txErr != nil {
		return dbus.MakeFailedError(fmt.Errorf("begin: %w", txErr))
	}
	d.logEvent(tx.ID, "TransactionCreated", "")
	act := transaction.Action{
		Type:   transaction.ActionCreateService,
		Target: name,
		Params: map[string]string{"content": content},
	}
	if txErr := d.manager.AddAction(tx, act); txErr != nil {
		return dbus.MakeFailedError(fmt.Errorf("add action: %w", txErr))
	}
	payload, _ := json.Marshal(map[string]string{"type": string(act.Type), "target": act.Target})
	d.logEvent(tx.ID, "ActionAdded", string(payload))
	if txErr := d.manager.Commit(tx); txErr != nil {
		return dbus.MakeFailedError(fmt.Errorf("commit: %w", txErr))
	}
	commitPayload, _ := json.Marshal(map[string]string{"result": "success"})
	d.logEvent(tx.ID, "CommitFinished", string(commitPayload))
	log.Info("service created via DBus", "name", name)
	return nil
}
