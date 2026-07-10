package daemon

import (
	"encoding/json"
	"fmt"

	"github.com/godbus/dbus/v5"
	"github.com/twlfo/sysmanager/libsyscore/transaction"
)

func (d *Daemon) BeginTransaction() (string, *dbus.Error) {
	if err := d.checkAuth("BeginTransaction", ""); err != nil {
		return "", err
	}
	tx, txErr := d.manager.Begin()
	if txErr != nil {
		return "", dbus.MakeFailedError(fmt.Errorf("begin: %w", txErr))
	}
	return tx.ID, nil
}

func (d *Daemon) AddAction(txID, actionType, target string) *dbus.Error {
	return d.AddActionWithParams(txID, actionType, target, "{}")
}

func (d *Daemon) AddActionWithParams(txID, actionType, target, paramsJSON string) *dbus.Error {
	if err := d.checkAuth("AddAction", target); err != nil {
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
		return dbus.MakeFailedError(fmt.Errorf("add action: %w", txErr))
	}
	return nil
}

func (d *Daemon) Preview(txID string) (string, *dbus.Error) {
	if err := d.checkAuth("Preview", ""); err != nil {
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
	return diff.JSON(), nil
}

func (d *Daemon) Commit(txID string) *dbus.Error {
	if err := d.checkAuth("Commit", ""); err != nil {
		return err
	}
	tx, txErr := d.manager.Get(txID)
	if txErr != nil {
		return dbus.MakeFailedError(fmt.Errorf("get tx: %w", txErr))
	}
	if txErr := d.manager.Commit(tx); txErr != nil {
		return dbus.MakeFailedError(fmt.Errorf("commit: %w", txErr))
	}
	return nil
}

func (d *Daemon) Rollback(txID string) *dbus.Error {
	if err := d.checkAuth("Rollback", ""); err != nil {
		return err
	}
	tx, txErr := d.manager.Get(txID)
	if txErr != nil {
		return dbus.MakeFailedError(fmt.Errorf("get tx: %w", txErr))
	}
	if txErr := d.manager.Rollback(tx); txErr != nil {
		return dbus.MakeFailedError(fmt.Errorf("rollback: %w", txErr))
	}
	return nil
}

func (d *Daemon) History() (string, *dbus.Error) {
	if err := d.checkAuth("History", ""); err != nil {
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
	return string(b), nil
}
