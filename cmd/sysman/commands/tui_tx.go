package commands

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
)

// renderDiffTview converts a daemon Preview / DiffTransaction JSON payload into
// a tview dynamic-color string and reports whether any changes are present.
func renderDiffTview(raw string) (string, bool) {
	var d diffData
	if err := json.Unmarshal([]byte(raw), &d); err != nil {
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" || strings.Contains(trimmed, "(no changes)") {
			return "[gray]  (no changes)[white]", false
		}
		return tview.Escape(raw), true
	}
	if len(d.Entries) == 0 {
		return "[gray]  (no changes)[white]", false
	}

	var b strings.Builder
	totalIns, totalDel := 0, 0

	for _, e := range d.Entries {
		fileIns, fileDel := 0, 0

		icon := " "
		switch e.Type {
		case "added":
			icon = "[green]+[white]"
		case "removed":
			icon = "[red]-[white]"
		case "changed":
			icon = "[aqua]~[white]"
		}

		label := e.Component + "/" + e.Key
		if e.Component == "configs" {
			label = e.Key
		}
		fmt.Fprintf(&b, "  %s [::b]%s[::-]\n", icon, tview.Escape(label))

		if e.Body != "" {
			for _, line := range strings.Split(e.Body, "\n") {
				if line == "" {
					continue
				}
				op := line[0]
				text := tview.Escape(line[1:])
				switch op {
				case '+':
					fileIns++
					fmt.Fprintf(&b, "    [green]+%s[white]\n", text)
				case '-':
					fileDel++
					fmt.Fprintf(&b, "    [red]-%s[white]\n", text)
				case '@':
					fmt.Fprintf(&b, "    [aqua]%s[white]\n", tview.Escape(line))
				default:
					fmt.Fprintf(&b, "     [yellow]%s[white]\n", tview.Escape(line))
				}
			}
		} else if e.Field != "" {
			fmt.Fprintf(&b, "      %s: %s -> %s\n",
				tview.Escape(e.Field),
				tview.Escape(boolOnOff(e.Before)),
				tview.Escape(boolOnOff(e.After)),
			)
		}

		if fileIns > 0 || fileDel > 0 {
			var parts []string
			if fileIns > 0 {
				parts = append(parts, fmt.Sprintf("[green]%d insertion%s(+)[white]", fileIns, plural(fileIns)))
			}
			if fileDel > 0 {
				parts = append(parts, fmt.Sprintf("[red]%d deletion%s(-)[white]", fileDel, plural(fileDel)))
			}
			fmt.Fprintf(&b, "      %s\n", strings.Join(parts, ", "))
			totalIns += fileIns
			totalDel += fileDel
		}
	}

	if len(d.Entries) > 1 && (totalIns > 0 || totalDel > 0) {
		var parts []string
		if totalIns > 0 {
			parts = append(parts, fmt.Sprintf("[green]%d insertion%s(+)[white]", totalIns, plural(totalIns)))
		}
		if totalDel > 0 {
			parts = append(parts, fmt.Sprintf("[red]%d deletion%s(-)[white]", totalDel, plural(totalDel)))
		}
		fmt.Fprintf(&b, "\n  [::b]%d item%s changed[::-], %s\n",
			len(d.Entries), plural(len(d.Entries)), strings.Join(parts, ", "))
	}

	return b.String(), true
}

// runTxModal executes a SysManager transaction with an interactive diff preview
// modal before committing. Cancels cleanly on abort or error.
func (y *yastApp) runTxModal(title, reason string, actions []actionDef, onCommitted func()) {
	var txID string
	if err := dbusCall(y.obj, "BeginTransaction").Store(&txID); err != nil {
		y.setStatus(fmt.Sprintf("[red]BeginTransaction failed: %s[white]", tview.Escape(err.Error())))
		return
	}

	if reason != "" {
		_ = dbusCall(y.obj, "SetReason", txID, reason).Store()
	}

	for _, a := range actions {
		if err := dbusCall(y.obj, "AddAction", txID, a.Type, a.Target, a.Params).Store(); err != nil {
			cancelTx(y.obj, txID)
			y.setStatus(fmt.Sprintf("[red]AddAction (%s %s) failed: %s[white]", a.Type, tview.Escape(a.Target), tview.Escape(err.Error())))
			return
		}
	}

	var preview string
	if err := dbusCall(y.obj, "Preview", txID).Store(&preview); err != nil {
		cancelTx(y.obj, txID)
		y.setStatus(fmt.Sprintf("[red]Preview failed: %s[white]", tview.Escape(err.Error())))
		return
	}

	rendered, changed := renderDiffTview(preview)
	if !changed {
		cancelTx(y.obj, txID)
		y.setStatus(fmt.Sprintf("[yellow]%s: nothing to do (no changes)[white]", tview.Escape(title)))
		return
	}

	diffView := tview.NewTextView().
		SetDynamicColors(true).
		SetScrollable(true).
		SetWrap(true).
		SetText(rendered)
	diffView.SetBorder(true).SetTitle(fmt.Sprintf(" Preview: %s ", title))

	btnForm := tview.NewForm()
	btnForm.SetButtonsAlign(tview.AlignRight)

	abort := func() {
		cancelTx(y.obj, txID)
		y.closeOverlay("diff")
		y.setStatus("[yellow]Transaction cancelled.[white]")
	}

	commit := func() {
		var result string
		err := dbusCall(y.obj, "Commit", txID).Store(&result)
		y.closeOverlay("diff")
		if err != nil {
			cancelTx(y.obj, txID)
			y.showMessageModal("Commit Failed", err.Error())
			y.setStatus(fmt.Sprintf("[red]Commit failed: %s[white]", tview.Escape(err.Error())))
			return
		}
		var cr struct {
			Success    bool   `json:"success"`
			TxID       string `json:"transaction_id"`
			DurationMs int64  `json:"duration_ms"`
		}
		if json.Unmarshal([]byte(result), &cr) == nil && cr.Success {
			y.setStatus(fmt.Sprintf("[green]%s committed in %dms (tx %s)[white]", tview.Escape(title), cr.DurationMs, cr.TxID))
		} else {
			y.setStatus(fmt.Sprintf("[green]%s committed.[white]", tview.Escape(title)))
		}
		if onCommitted != nil {
			onCommitted()
		}
	}

	btnForm.AddButton("Commit", commit)
	btnForm.AddButton("Cancel", abort)
	btnForm.SetCancelFunc(abort)

	box := tview.NewFlex().SetDirection(tview.FlexRow).
		AddItem(diffView, 0, 1, false).
		AddItem(btnForm, 3, 0, true)

	box.SetInputCapture(func(ev *tcell.EventKey) *tcell.EventKey {
		switch ev.Key() {
		case tcell.KeyEscape:
			abort()
			return nil
		case tcell.KeyUp:
			row, col := diffView.GetScrollOffset()
			if row > 0 {
				diffView.ScrollTo(row-1, col)
			}
			return nil
		case tcell.KeyDown:
			row, col := diffView.GetScrollOffset()
			diffView.ScrollTo(row+1, col)
			return nil
		case tcell.KeyPgUp:
			row, col := diffView.GetScrollOffset()
			if row > 10 {
				diffView.ScrollTo(row-10, col)
			} else {
				diffView.ScrollTo(0, col)
			}
			return nil
		case tcell.KeyPgDn:
			row, col := diffView.GetScrollOffset()
			diffView.ScrollTo(row+10, col)
			return nil
		}
		return ev
	})

	modal := y.centerBox(box, 88, 26)
	y.pages.AddPage("diff", modal, true, true)
	y.app.SetFocus(btnForm)
}
