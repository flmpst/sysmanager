package commands

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/gdamore/tcell/v2"
	"github.com/godbus/dbus/v5"
	"github.com/rivo/tview"
)

type yastModule struct {
	ID       string
	Label    string
	Category string
	Shortcut rune
	Render   func(y *yastApp) (tview.Primitive, tview.Primitive, string)
}

type yastApp struct {
	app        *tview.Application
	pages      *tview.Pages
	obj        dbus.BusObject
	header     *tview.TextView
	sidebar    *tview.List
	content    *tview.Flex
	status     *tview.TextView
	modules    []yastModule
	activeMod  string
	activePane tview.Primitive
	baseStatus string
	onSidebar  bool
}

func handleTUI(conn *dbus.Conn, obj dbus.BusObject, args []string) {
	y := &yastApp{
		app:     tview.NewApplication(),
		pages:   tview.NewPages(),
		obj:     obj,
		content: tview.NewFlex().SetDirection(tview.FlexRow),
	}
	y.app.EnableMouse(true)

	y.modules = []yastModule{
		{ID: "overview", Label: "System Overview", Category: "System", Shortcut: '1', Render: renderOverviewModule},
		{ID: "config", Label: "System Settings", Category: "System", Shortcut: '2', Render: renderConfigModule},
		{ID: "services", Label: "Services (systemd)", Category: "System", Shortcut: '3', Render: renderServicesModule},
		{ID: "software", Label: "Software & Updates", Category: "Software", Shortcut: '4', Render: renderSoftwareModule},
		{ID: "repos", Label: "Repositories", Category: "Software", Shortcut: '5', Render: renderReposModule},
		{ID: "boot", Label: "Bootloader", Category: "Hardware & Boot", Shortcut: '6', Render: renderBootModule},
		{ID: "network", Label: "Network", Category: "Hardware & Boot", Shortcut: '7', Render: renderNetworkModule},
		{ID: "snapshots", Label: "Snapshots (Btrfs)", Category: "Recovery", Shortcut: '8', Render: renderSnapshotsModule},
		{ID: "history", Label: "Transactions", Category: "Recovery", Shortcut: '9', Render: renderHistoryModule},
	}

	y.header = tview.NewTextView().
		SetDynamicColors(true).
		SetTextAlign(tview.AlignLeft)
	y.header.SetBackgroundColor(tcell.ColorNavy)
	y.refreshHeader()

	y.sidebar = tview.NewList().
		ShowSecondaryText(false).
		SetHighlightFullLine(true).
		SetMainTextColor(tcell.ColorWhite).
		SetSelectedBackgroundColor(tcell.ColorTeal).
		SetSelectedTextColor(tcell.ColorBlack)
	y.sidebar.SetBorder(true).SetTitle(" YaST Modules ")
	y.sidebar.SetFocusFunc(func() { y.applyFocusVisuals(true) })
	y.sidebar.SetBlurFunc(func() { y.applyFocusVisuals(false) })

	for i, m := range y.modules {
		idx := i
		mod := m
		y.sidebar.AddItem(mod.Label, mod.Category, mod.Shortcut, func() {
			y.openModule(mod.ID, true)
			y.sidebar.SetCurrentItem(idx)
		})
	}
	y.sidebar.SetChangedFunc(func(index int, _, _ string, _ rune) {
		if index >= 0 && index < len(y.modules) {
			if y.activeMod != y.modules[index].ID {
				y.openModule(y.modules[index].ID, false)
			}
		}
	})

	y.status = tview.NewTextView().
		SetDynamicColors(true).
		SetTextAlign(tview.AlignLeft)
	y.status.SetBackgroundColor(tcell.ColorBlack)

	body := tview.NewFlex().SetDirection(tview.FlexColumn).
		AddItem(y.sidebar, 28, 0, true).
		AddItem(y.content, 0, 1, false)

	helpBtn := makeTopButton("F1 Help", func() { y.showHelpModal() })
	refreshBtn := makeTopButton("F5 Refresh", func() { y.refreshCurrentModule() })
	quitBtn := makeTopButton("q Quit", func() { y.app.Stop() })

	topBar := tview.NewFlex().SetDirection(tview.FlexColumn).
		AddItem(y.header, 0, 1, false).
		AddItem(helpBtn, 11, 0, false).
		AddItem(nil, 1, 0, false).
		AddItem(refreshBtn, 14, 0, false).
		AddItem(nil, 1, 0, false).
		AddItem(quitBtn, 10, 0, false)

	root := tview.NewFlex().SetDirection(tview.FlexRow).
		AddItem(topBar, 1, 0, false).
		AddItem(body, 0, 1, true).
		AddItem(y.status, 1, 0, false)

	y.pages.AddPage("root", root, true, true)

	y.app.SetInputCapture(func(ev *tcell.EventKey) *tcell.EventKey {
		front, _ := y.pages.GetFrontPage()

		// Inside modal/form/diff/help overlays, let the overlay handle keys
		// except F10 to exit the application.
		if front != "root" {
			if ev.Key() == tcell.KeyF10 {
				y.app.Stop()
				return nil
			}
			return ev
		}

		// When typing in an InputField or Form, do not hijack printable shortcuts.
		focused := y.app.GetFocus()
		_, isInput := focused.(*tview.InputField)
		_, isForm := focused.(*tview.Form)

		switch ev.Key() {
		case tcell.KeyF10:
			y.app.Stop()
			return nil
		case tcell.KeyF1:
			y.showHelpModal()
			return nil
		case tcell.KeyF5:
			y.refreshCurrentModule()
			return nil
		case tcell.KeyTab, tcell.KeyBacktab:
			if !isInput && !isForm {
				if focused == y.sidebar && y.activePane != nil {
					y.app.SetFocus(y.activePane)
				} else {
					y.app.SetFocus(y.sidebar)
				}
				return nil
			}
		case tcell.KeyEscape:
			if !isInput {
				y.app.SetFocus(y.sidebar)
				return nil
			}
		}

		if !isInput && !isForm {
			switch ev.Rune() {
			case 'q':
				y.app.Stop()
				return nil
			case '?':
				y.showHelpModal()
				return nil
			}
		}
		return ev
	})

	initialMod := "overview"
	initialIdx := 0
	if len(args) > 0 {
		want := strings.ToLower(strings.TrimSpace(args[0]))
		for i, m := range y.modules {
			if m.ID == want || strings.HasPrefix(m.ID, want) {
				initialMod = m.ID
				initialIdx = i
				break
			}
		}
	}

	y.sidebar.SetCurrentItem(initialIdx)
	y.openModule(initialMod, len(args) > 0)

	if err := y.app.SetRoot(y.pages, true).Run(); err != nil {
		Fatal("tui: %v", err)
	}
}

func (y *yastApp) refreshHeader() {
	host := "FlmpLinux"
	kernel := ""
	var raw string
	if err := dbusCall(y.obj, "SystemStatus").Store(&raw); err == nil {
		var hw hwEntry
		if json.Unmarshal([]byte(raw), &hw) == nil {
			if hw.System.Hostname != "" {
				host = hw.System.Hostname
			}
			if hw.System.OS != "" {
				host += " (" + strings.TrimSpace(hw.System.OS+" "+hw.System.OSVersion) + ")"
			}
			kernel = hw.System.Kernel
		}
	}
	right := ""
	if kernel != "" {
		right = " | Kernel " + tview.Escape(kernel)
	}
	y.header.SetText(fmt.Sprintf(" [yellow::b]FlmpLinux SysManager Control Center[::-] [white]— %s%s",
		tview.Escape(host), right))
}

func (y *yastApp) openModule(id string, focusRight bool) {
	for _, m := range y.modules {
		if m.ID != id {
			continue
		}
		y.activeMod = m.ID
		view, focusTarget, hint := m.Render(y)
		y.content.Clear()
		y.content.AddItem(view, 0, 1, true)
		y.activePane = focusTarget
		y.applyFocusVisuals(!focusRight)
		if hint != "" {
			y.setStatus(hint)
		}
		if focusRight && focusTarget != nil {
			y.app.SetFocus(focusTarget)
		}
		return
	}
}

func (y *yastApp) refreshCurrentModule() {
	y.refreshHeader()
	if y.activeMod != "" {
		y.openModule(y.activeMod, true)
	}
}

func (y *yastApp) setStatus(msg string) {
	y.baseStatus = msg
	y.applyFocusVisuals(y.onSidebar)
}

type borderStylable interface {
	SetBorderColor(tcell.Color) *tview.Box
	SetTitleColor(tcell.Color) *tview.Box
}

func (y *yastApp) applyFocusVisuals(onSidebar bool) {
	y.onSidebar = onSidebar

	if onSidebar {
		y.sidebar.SetBorderColor(tcell.ColorAqua)
		y.sidebar.SetTitleColor(tcell.ColorYellow)
	} else {
		y.sidebar.SetBorderColor(tcell.ColorGray)
		y.sidebar.SetTitleColor(tcell.ColorGray)
	}

	if b, ok := y.activePane.(borderStylable); ok {
		if !onSidebar {
			b.SetBorderColor(tcell.ColorAqua)
			b.SetTitleColor(tcell.ColorYellow)
		} else {
			b.SetBorderColor(tcell.ColorGray)
			b.SetTitleColor(tcell.ColorGray)
		}
	}

	badge := "[black:yellow] WORKSPACE [-:-] "
	if onSidebar {
		badge = "[black:aqua] SIDEBAR [-:-] "
	}
	y.status.SetText(" " + badge + y.baseStatus)
}

func (y *yastApp) closeOverlay(name string) {
	y.pages.RemovePage(name)
	if y.activePane != nil {
		y.app.SetFocus(y.activePane)
	} else {
		y.app.SetFocus(y.sidebar)
	}
}

func (y *yastApp) centerBox(p tview.Primitive, width, height int) tview.Primitive {
	return tview.NewFlex().
		AddItem(nil, 0, 1, false).
		AddItem(tview.NewFlex().SetDirection(tview.FlexRow).
			AddItem(nil, 0, 1, false).
			AddItem(p, height, 1, true).
			AddItem(nil, 0, 1, false), width, 1, true).
		AddItem(nil, 0, 1, false)
}

func (y *yastApp) showMessageModal(title, body string) {
	modal := tview.NewModal().
		SetText(title + "\n\n" + body).
		AddButtons([]string{"OK"}).
		SetDoneFunc(func(_ int, _ string) {
			y.closeOverlay("modal")
		})
	y.pages.AddPage("modal", modal, true, true)
	y.app.SetFocus(modal)
}

func (y *yastApp) showConfirmModal(title, body, confirmLabel string, onConfirm func()) {
	modal := tview.NewModal().
		SetText(title + "\n\n" + body).
		AddButtons([]string{confirmLabel, "Cancel"}).
		SetDoneFunc(func(idx int, _ string) {
			y.closeOverlay("modal")
			if idx == 0 && onConfirm != nil {
				onConfirm()
			}
		})
	y.pages.AddPage("modal", modal, true, true)
	y.app.SetFocus(modal)
}

func (y *yastApp) showFormModal(title string, form *tview.Form, width, height int) {
	form.SetBorder(true).SetTitle(" " + title + " ")
	form.SetButtonsAlign(tview.AlignRight)
	form.SetCancelFunc(func() {
		y.closeOverlay("form")
	})
	y.pages.AddPage("form", y.centerBox(form, width, height), true, true)
	y.app.SetFocus(form)
}

func (y *yastApp) showTextModal(title, content string) {
	tv := tview.NewTextView().
		SetDynamicColors(true).
		SetScrollable(true).
		SetWrap(true).
		SetText(content)
	tv.SetBorder(true).SetTitle(" " + title + " (Esc/q to close) ")
	tv.SetInputCapture(func(ev *tcell.EventKey) *tcell.EventKey {
		if ev.Key() == tcell.KeyEscape || ev.Key() == tcell.KeyEnter || ev.Rune() == 'q' {
			y.closeOverlay("text")
			return nil
		}
		return ev
	})
	y.pages.AddPage("text", y.centerBox(tv, 90, 26), true, true)
	y.app.SetFocus(tv)
}

func (y *yastApp) showHelpModal() {
	helpText := strings.Join([]string{
		"[yellow::b]FlmpLinux SysManager Control Center (YaST2-style TUI)[::-]",
		"",
		"[aqua::b]Global Navigation[::-]",
		"  [white]1-9        Jump directly to a module",
		"  Tab        Switch focus between Modules sidebar and active workspace",
		"  Esc        Return focus to sidebar / close current popup",
		"  F5         Refresh current module from sysmgr daemon",
		"  F1 / ?     Show this help overlay",
		"  q / F10    Quit SysManager Control Center",
		"",
		"[aqua::b]Transactional Safety[::-]",
		"  All system configuration, service, and package changes run through",
		"  sysmgr transactions (Begin -> Preview Diff -> Commit) and can be",
		"  audited or rolled back from the [yellow]Transactions[white] module.",
		"",
		"[aqua::b]Direct Launch[::-]",
		"  You can launch directly into a module, e.g.:",
		"    sysman tui services | software | config | boot | network | snapshots",
	}, "\n")
	y.showTextModal("Help & Keybindings", helpText)
}

type actionBtn struct {
	Label   string
	OnClick func()
}

func makeTopButton(label string, onClick func()) *tview.Button {
	btn := tview.NewButton(" " + label + " ")
	btn.SetBackgroundColor(tcell.ColorDarkBlue)
	btn.SetLabelColor(tcell.ColorYellow)
	btn.SetBackgroundColorActivated(tcell.ColorTeal)
	btn.SetLabelColorActivated(tcell.ColorBlack)
	btn.SetSelectedFunc(onClick)
	return btn
}

func makeActionBar(buttons ...actionBtn) *tview.Flex {
	bar := tview.NewFlex().SetDirection(tview.FlexColumn)
	for i, b := range buttons {
		if i > 0 {
			bar.AddItem(nil, 1, 0, false)
		}
		fn := b.OnClick
		btn := tview.NewButton(" " + b.Label + " ")
		btn.SetBackgroundColor(tcell.ColorDarkBlue)
		btn.SetLabelColor(tcell.ColorWhite)
		btn.SetBackgroundColorActivated(tcell.ColorTeal)
		btn.SetLabelColorActivated(tcell.ColorBlack)
		btn.SetSelectedFunc(fn)
		bar.AddItem(btn, len(b.Label)+4, 0, false)
	}
	bar.AddItem(nil, 0, 1, false)
	return bar
}
