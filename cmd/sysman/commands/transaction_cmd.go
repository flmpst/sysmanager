package commands

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"codeberg.org/flmp/sysmanager/libsyscore/state"
	"github.com/godbus/dbus/v5"
)

type rawTx struct {
	ID          string          `json:"id"`
	Actions     []rawAction     `json:"actions"`
	StateBefore json.RawMessage `json:"state_before"`
	StateAfter  json.RawMessage `json:"state_after"`
	Status      string          `json:"status"`
	Reason      string          `json:"reason,omitempty"`
	CreatedAt   string          `json:"created_at"`
	CommittedAt *string         `json:"committed_at,omitempty"`
}

type rawAction struct {
	Type   string            `json:"type"`
	Target string            `json:"target"`
	Params map[string]string `json:"params,omitempty"`
}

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
	err := dbusCall(obj, "AddAction", args[0], args[1], args[2], paramsJSON).Store()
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
	fmt.Println(RenderDiff(result))
}

func txCommit(conn *dbus.Conn, obj dbus.BusObject, args []string) {
	if len(args) < 1 {
		Fatal("usage: sysman transaction commit <tx_id>")
	}
	var result string
	err := dbusCall(obj, "Commit", args[0]).Store(&result)
	if err != nil {
		Fatal("error: %v", err)
	}
	type cr struct {
		Success    bool   `json:"success"`
		TxID       string `json:"transaction_id"`
		DurationMs int64  `json:"duration_ms"`
	}
	var r cr
	if err := json.Unmarshal([]byte(result), &r); err == nil && r.Success {
		fmt.Printf("committed in %dms\n", r.DurationMs)
	} else {
		fmt.Println(result)
	}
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

func handleTopRollback(conn *dbus.Conn, obj dbus.BusObject, args []string) {
	txRollback(conn, obj, args)
}

func txShow(conn *dbus.Conn, obj dbus.BusObject, args []string) {
	if len(args) < 1 {
		Fatal("usage: sysman transaction show <tx_id>")
	}
	var result string
	err := dbusCall(obj, "GetTransaction", args[0]).Store(&result)
	if err != nil {
		Fatal("error: %v", err)
	}
	fmt.Println(result)
}

func txDiff(conn *dbus.Conn, obj dbus.BusObject, args []string) {
	if len(args) < 1 {
		Fatal("usage: sysman transaction diff <tx_id>")
	}
	var result string
	if err := dbusCall(obj, "GetTransaction", args[0]).Store(&result); err != nil {
		Fatal("error: %v", err)
	}
	var tx rawTx
	if err := json.Unmarshal([]byte(result), &tx); err != nil {
		Fatal("error: %v", err)
	}
	if len(tx.StateBefore) == 0 || len(tx.StateAfter) == 0 {
		fmt.Println("  (no state captured)")
		return
	}
	var before, after state.SystemState
	if err := json.Unmarshal(tx.StateBefore, &before); err != nil {
		Fatal("error: state_before: %v", err)
	}
	if err := json.Unmarshal(tx.StateAfter, &after); err != nil {
		Fatal("error: state_after: %v", err)
	}
	d := before.Diff(&after)
	fmt.Print(RenderDiff(d.JSON()))
}

func txHistory(conn *dbus.Conn, obj dbus.BusObject, args []string) {
	raw := len(args) > 0 && args[0] == "--json"

	var result string
	err := dbusCall(obj, "History").Store(&result)
	if err != nil {
		Fatal("error: %v", err)
	}

	if raw {
		fmt.Println(result)
		return
	}

	fmt.Println(FormatHistory(result))
}

func FormatHistory(raw string) string {
	var txs []rawTx
	if err := json.Unmarshal([]byte(raw), &txs); err != nil {
		return raw
	}
	if len(txs) == 0 {
		return "  (no transactions)"
	}

	var b strings.Builder
	for i, tx := range txs {
		if i > 0 {
			b.WriteString("---\n")
		}
		fmt.Fprintf(&b, "Transaction %s\n", tx.ID)

		created := compactTime(tx.CreatedAt)
		fmt.Fprintf(&b, "  Created:  %s\n", created)

		if tx.CommittedAt != nil {
			committed := compactTime(*tx.CommittedAt)
			dur := duration(tx.CreatedAt, *tx.CommittedAt)
			fmt.Fprintf(&b, "  Committed: %s  (%s)\n", committed, dur)
		}

		fmt.Fprintf(&b, "  Status:   %s\n", tx.Status)

		if tx.Reason != "" {
			fmt.Fprintf(&b, "  Reason:   %s\n", tx.Reason)
		}

		if len(tx.Actions) > 0 {
			fmt.Fprintf(&b, "  Actions:\n")
			for n, a := range tx.Actions {
				desc := fmt.Sprintf("%s %s", a.Type, a.Target)
				if op, ok := a.Params["operation"]; ok && op != "" {
					desc = fmt.Sprintf("%s %s (%s)", a.Type, a.Target, op)
				}
				fmt.Fprintf(&b, "    %d.  %s\n", n+1, desc)
			}
		}

		if tx.Status == "committed" {
			fmt.Fprintf(&b, "  Rollback: available\n")
		}
	}
	return b.String()
}

func compactTime(t string) string {
	// 2026-07-10T18:27:04+08:00 → 2026-07-10 18:27:04
	s := strings.Replace(t, "T", " ", 1)
	if idx := strings.LastIndex(s, "+"); idx > 0 {
		s = s[:idx]
	}
	if idx := strings.LastIndex(s, "-"); idx > 10 {
		s = s[:idx]
	}
	if idx := strings.LastIndexByte(s, '.'); idx > 0 {
		s = s[:idx]
	}
	return s
}

func duration(start, end string) string {
	st, err1 := time.Parse(time.RFC3339, start)
	et, err2 := time.Parse(time.RFC3339, end)
	if err1 != nil || err2 != nil {
		return ""
	}
	d := et.Sub(st)
	if d < time.Second {
		return fmt.Sprintf("%dms", d.Milliseconds())
	}
	if d < time.Minute {
		return fmt.Sprintf("%.1fs", d.Seconds())
	}
	return fmt.Sprintf("%dm%ds", int(d.Minutes()), int(d.Seconds())%60)
}
