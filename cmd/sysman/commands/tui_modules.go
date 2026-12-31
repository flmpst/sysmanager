package commands

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
)

func setTableHeader(tbl *tview.Table, headers ...string) {
	for col, h := range headers {
		cell := tview.NewTableCell(" " + h + " ").
			SetTextColor(tcell.ColorYellow).
			SetAttributes(tcell.AttrBold).
			SetSelectable(false)
		if col == len(headers)-1 {
			cell.SetExpansion(1)
		}
		tbl.SetCell(0, col, cell)
	}
}

// --- 1. System Overview & Doctor ---

func renderOverviewModule(y *yastApp) (tview.Primitive, tview.Primitive, string) {
	info := tview.NewTextView().
		SetDynamicColors(true).
		SetScrollable(true).
		SetWrap(true)
	info.SetBorder(true).SetTitle(" System Overview & 7-Day Digest ")

	var b strings.Builder

	var raw string
	if err := dbusCall(y.obj, "SystemStatus").Store(&raw); err != nil {
		fmt.Fprintf(&b, "[red]Unable to reach sysmgr daemon: %s[white]\n", tview.Escape(err.Error()))
	} else {
		var hw hwEntry
		if err := json.Unmarshal([]byte(raw), &hw); err != nil {
			fmt.Fprintf(&b, "[red]Parse SystemStatus error: %s[white]\n", tview.Escape(err.Error()))
		} else {
			b.WriteString("[aqua::b]Host & Hardware[::-]\n")
			fmt.Fprintf(&b, "  [yellow]Hostname:[white]      %s\n", tview.Escape(hw.System.Hostname))
			if hw.System.OS != "" {
				fmt.Fprintf(&b, "  [yellow]OS:[white]            %s %s\n", tview.Escape(hw.System.OS), tview.Escape(hw.System.OSVersion))
			}
			fmt.Fprintf(&b, "  [yellow]Kernel:[white]        %s (%s)\n", tview.Escape(hw.System.Kernel), tview.Escape(hw.System.Arch))
			if hw.VirtualMachine {
				b.WriteString("  [yellow]Environment:[white]   Virtual Machine\n")
			}
			if hw.CPU != nil {
				fmt.Fprintf(&b, "  [yellow]CPU:[white]           %s (%dC / %dT)\n", tview.Escape(hw.CPU.Model), hw.CPU.Cores, hw.CPU.Threads)
			}
			if hw.Memory != nil {
				totalMB := float64(hw.Memory.TotalKB) / 1024
				availMB := float64(hw.Memory.AvailKB) / 1024
				fmt.Fprintf(&b, "  [yellow]Memory:[white]        %.0f MB total / %.0f MB available\n", totalMB, availMB)
			}
			for _, gpu := range hw.GPU {
				fmt.Fprintf(&b, "  [yellow]GPU:[white]           %s\n", tview.Escape(gpu.Model))
			}
			for _, fs := range hw.Filesystems {
				fmt.Fprintf(&b, "  [yellow]Filesystem:[white]    %-16s %-8s %s total / %s free\n",
					tview.Escape(fs.MountPoint), tview.Escape(fs.FSType),
					bytesHuman(fs.TotalBytes), bytesHuman(fs.AvailBytes))
			}
		}
	}

	b.WriteString("\n[aqua::b]Recent Activity & Health Digest[::-]\n")
	var dgRaw string
	if err := dbusCall(y.obj, "SystemDigest").Store(&dgRaw); err == nil {
		var dg struct {
			PeriodDays    int      `json:"period_days"`
			UptimeHours   float64  `json:"uptime_hours"`
			Committed     int      `json:"committed"`
			RolledBack    int      `json:"rolled_back"`
			Failed        int      `json:"failed"`
			Cancelled     int      `json:"cancelled"`
			Installs      int      `json:"installs"`
			Removals      int      `json:"removals"`
			Snapshots     int      `json:"snapshots"`
			AutoSnapshots int      `json:"auto_snapshots"`
			SnapFreeBytes int64    `json:"snap_free_bytes,omitempty"`
			Anomalies     []string `json:"anomalies,omitempty"`
		}
		if json.Unmarshal([]byte(dgRaw), &dg) == nil {
			if dg.UptimeHours > 0 {
				fmt.Fprintf(&b, "  [yellow]Uptime:[white]        %.1f hours\n", dg.UptimeHours)
			}
			fmt.Fprintf(&b, "  [yellow]Transactions:[white]  %d committed, %d rolled back, %d failed (last %dd)\n",
				dg.Committed, dg.RolledBack, dg.Failed, dg.PeriodDays)
			fmt.Fprintf(&b, "  [yellow]Packages:[white]      %d installed, %d removed\n", dg.Installs, dg.Removals)
			fmt.Fprintf(&b, "  [yellow]Snapshots:[white]     %d total (%d automatic)", dg.Snapshots, dg.AutoSnapshots)
			if dg.SnapFreeBytes > 0 {
				fmt.Fprintf(&b, " — %s free", bytesHuman(dg.SnapFreeBytes))
			}
			b.WriteString("\n")
			if len(dg.Anomalies) > 0 {
				b.WriteString("  [red]Anomalies:[white]\n")
				for _, a := range dg.Anomalies {
					fmt.Fprintf(&b, "    [red]![white] %s\n", tview.Escape(a))
				}
			} else {
				b.WriteString("  [green]Status:[white]        No anomalies detected.\n")
			}
		}
	} else {
		fmt.Fprintf(&b, "  [gray]SystemDigest unavailable: %s[white]\n", tview.Escape(err.Error()))
	}

	info.SetText(b.String())

	actions := tview.NewList().ShowSecondaryText(false)
	actions.SetBorder(true).SetTitle(" Quick Diagnostics & Maintenance ")
	actions.AddItem("Run System Doctor (Diagnose)", "", 'd', func() {
		y.showDoctorModal()
	})
	actions.AddItem("Analyze Boot Time (systemd-analyze)", "", 'b', func() {
		y.showBootTimeModal()
	})
	actions.AddItem("Create Diagnostic Bundle", "", 'r', func() {
		var path string
		if err := dbusCall(y.obj, "CreateDiagnosticBundle").Store(&path); err != nil {
			y.showMessageModal("Diagnostic Bundle Failed", err.Error())
			return
		}
		y.showMessageModal("Diagnostic Bundle Created", "Saved to:\n"+path)
		y.setStatus("[green]Diagnostic bundle saved: " + tview.Escape(path) + "[white]")
	})
	actions.AddItem("Sync Package Repositories", "", 's', func() {
		if err := dbusCall(y.obj, "RepoSync").Store(); err != nil {
			y.showMessageModal("Repo Sync Failed", err.Error())
			return
		}
		y.setStatus("[green]Repositories synced successfully.[white]")
	})

	layout := tview.NewFlex().SetDirection(tview.FlexRow).
		AddItem(info, 0, 2, false).
		AddItem(actions, 8, 0, true)

	return layout, actions, "[yellow]Overview:[white] d Doctor | b Boot Time | r Diagnostic Bundle | s Sync Repos | Tab Sidebar"
}

func (y *yastApp) showDoctorModal() {
	var b strings.Builder
	b.WriteString("[aqua::b]Subsystem Checks[::-]\n")

	checkCount := func(name, method string) {
		var raw string
		if err := dbusCall(y.obj, method).Store(&raw); err != nil {
			fmt.Fprintf(&b, "  [red]✗[white] %-20s %s\n", name, tview.Escape(err.Error()))
			return
		}
		var items []json.RawMessage
		_ = json.Unmarshal([]byte(raw), &items)
		fmt.Fprintf(&b, "  [green]✓[white] %-20s %d entries\n", name, len(items))
	}

	checkCount("Installed packages", "ListInstalledPackages")
	checkCount("Tracked services", "ListServices")
	checkCount("Btrfs snapshots", "ListSnapshots")
	checkCount("Transaction journal", "History")

	b.WriteString("\n[aqua::b]Daemon Module Diagnostics[::-]\n")
	var diagRaw string
	if err := dbusCall(y.obj, "Diagnose").Store(&diagRaw); err != nil {
		fmt.Fprintf(&b, "  [red]✗[white] Diagnose error: %s\n", tview.Escape(err.Error()))
	} else {
		var problems []struct {
			ModuleID string `json:"module_id"`
			Severity string `json:"severity"`
			Title    string `json:"title"`
			Detail   string `json:"detail,omitempty"`
			FixHint  string `json:"fix_hint,omitempty"`
		}
		if json.Unmarshal([]byte(diagRaw), &problems) == nil {
			if len(problems) == 0 {
				b.WriteString("  [green]✓[white] No module issues detected.\n")
			}
			for _, p := range problems {
				badge := "[green]OK[white]"
				switch p.Severity {
				case "error":
					badge = "[red]FAIL[white]"
				case "warning":
					badge = "[yellow]WARN[white]"
				case "info":
					badge = "[aqua]INFO[white]"
				}
				fmt.Fprintf(&b, "  %s [%s] %s\n", badge, tview.Escape(p.ModuleID), tview.Escape(p.Title))
				if p.Detail != "" {
					fmt.Fprintf(&b, "      %s\n", tview.Escape(p.Detail))
				}
				if p.FixHint != "" {
					fmt.Fprintf(&b, "      [gray]Hint: %s[white]\n", tview.Escape(p.FixHint))
				}
			}
		}
	}

	y.showTextModal("System Doctor", b.String())
}

func (y *yastApp) showBootTimeModal() {
	var raw string
	if err := dbusCall(y.obj, "BootTime").Store(&raw); err != nil {
		y.showMessageModal("Boot Time Error", err.Error())
		return
	}
	var info struct {
		Summary       string `json:"summary"`
		CriticalChain string `json:"critical_chain"`
		Blame         string `json:"blame"`
	}
	if err := json.Unmarshal([]byte(raw), &info); err != nil {
		y.showTextModal("Boot Time", tview.Escape(raw))
		return
	}
	var b strings.Builder
	if info.Summary != "" {
		fmt.Fprintf(&b, "[yellow::b]%s[::-]\n\n", tview.Escape(info.Summary))
	}
	if info.CriticalChain != "" {
		b.WriteString("[aqua::b]Critical Chain[::-]\n")
		b.WriteString(tview.Escape(info.CriticalChain) + "\n\n")
	}
	if info.Blame != "" {
		b.WriteString("[aqua::b]Slowest Units[::-]\n")
		b.WriteString(tview.Escape(info.Blame) + "\n")
	}
	y.showTextModal("Boot Time Analysis", b.String())
}

// --- 2. System Settings (Semantic Config) ---

func (y *yastApp) readConfigTrimmed(path string) string {
	var content string
	if err := dbusCall(y.obj, "ReadConfig", path).Store(&content); err != nil {
		return "(not set)"
	}
	content = strings.TrimSpace(content)
	if content == "" {
		return "(empty)"
	}
	if idx := strings.IndexByte(content, '\n'); idx >= 0 {
		return strings.TrimSpace(content[:idx])
	}
	return content
}

func renderConfigModule(y *yastApp) (tview.Primitive, tview.Primitive, string) {
	hostname := y.readConfigTrimmed("/etc/hostname")
	timezone := y.readConfigTrimmed("/etc/timezone")
	locale := y.readConfigTrimmed("/etc/locale.conf")
	keymap := y.readConfigTrimmed("/etc/vconsole.conf")

	list := tview.NewList().
		ShowSecondaryText(true).
		SetHighlightFullLine(true)
	list.SetBorder(true).SetTitle(" System Configuration (Transactional Semantic Config) ")

	openSingleValueForm := func(title, fieldLabel, initial, verb string) {
		val := initial
		if val == "(not set)" || val == "(empty)" {
			val = ""
		}
		form := tview.NewForm()
		form.AddInputField(fieldLabel, val, 40, nil, func(text string) { val = text })
		form.AddButton("Preview & Apply", func() {
			v := strings.TrimSpace(val)
			if v == "" {
				return
			}
			y.closeOverlay("form")
			params := fmt.Sprintf(`{"verb":"%s"}`, verb)
			y.runTxModal(title, "tui: "+verb, []actionDef{{
				Type:   "semantic_config",
				Target: v,
				Params: params,
			}}, y.refreshCurrentModule)
		})
		form.AddButton("Cancel", func() { y.closeOverlay("form") })
		y.showFormModal(title, form, 64, 10)
	}

	list.AddItem("Hostname", "Current: "+hostname, 'h', func() {
		openSingleValueForm("Set Hostname", "Hostname", hostname, "set_hostname")
	})
	list.AddItem("Timezone", "Current: "+timezone+" (press Enter to search & pick)", 't', func() {
		y.openTimezonePicker(timezone)
	})
	list.AddItem("System Locale", "Current: "+locale+" (e.g. en_US.UTF-8, zh_CN.UTF-8)", 'l', func() {
		openSingleValueForm("Set Locale", "Locale", locale, "set_locale")
	})
	list.AddItem("Console Keymap", "Current: "+keymap+" (e.g. us)", 'k', func() {
		openSingleValueForm("Set Console Keymap", "Keymap", keymap, "set_keymap")
	})
	list.AddItem("NTP Time Synchronization", "Enable or disable systemd-timesyncd NTP", 'n', func() {
		choice := "true"
		form := tview.NewForm()
		form.AddDropDown("NTP Sync", []string{"true", "false"}, 0, func(opt string, _ int) { choice = opt })
		form.AddButton("Preview & Apply", func() {
			y.closeOverlay("form")
			y.runTxModal("Set NTP", "tui: set_ntp", []actionDef{{
				Type:   "semantic_config",
				Target: choice,
				Params: `{"verb":"set_ntp"}`,
			}}, y.refreshCurrentModule)
		})
		form.AddButton("Cancel", func() { y.closeOverlay("form") })
		y.showFormModal("NTP Time Synchronization", form, 56, 10)
	})
	list.AddItem("Add DNS Nameserver", "Append a nameserver to /etc/resolv.conf", 'd', func() {
		openSingleValueForm("Add DNS Server", "DNS IP", "", "add_dns")
	})
	list.AddItem("Remove DNS Nameserver", "Remove a nameserver from /etc/resolv.conf", 'D', func() {
		openSingleValueForm("Remove DNS Server", "DNS IP", "", "remove_dns")
	})
	list.AddItem("Add /etc/hosts Entry", "Map an IP address to a hostname", 'a', func() {
		var ip, host string
		form := tview.NewForm()
		form.AddInputField("IP Address", "", 36, nil, func(text string) { ip = text })
		form.AddInputField("Hostname", "", 36, nil, func(text string) { host = text })
		form.AddButton("Preview & Apply", func() {
			ip = strings.TrimSpace(ip)
			host = strings.TrimSpace(host)
			if ip == "" || host == "" {
				return
			}
			y.closeOverlay("form")
			params := fmt.Sprintf(`{"verb":"add_hosts","hostname":"%s"}`, EscapeJSON(host))
			y.runTxModal("Add Hosts Entry", "tui: add_hosts", []actionDef{{
				Type:   "semantic_config",
				Target: ip,
				Params: params,
			}}, y.refreshCurrentModule)
		})
		form.AddButton("Cancel", func() { y.closeOverlay("form") })
		y.showFormModal("Add /etc/hosts Entry", form, 64, 12)
	})
	list.AddItem("Remove /etc/hosts Entry", "Remove entries matching an IP address", 'r', func() {
		openSingleValueForm("Remove /etc/hosts Entry", "IP Address", "", "remove_hosts")
	})
	list.AddItem("View Config File (ReadConfig)", "Inspect /etc/resolv.conf, /etc/hosts, or any path", 'v', func() {
		path := "/etc/resolv.conf"
		form := tview.NewForm()
		form.AddInputField("File Path", path, 44, nil, func(text string) { path = text })
		form.AddButton("Open", func() {
			p := strings.TrimSpace(path)
			if p == "" {
				return
			}
			y.closeOverlay("form")
			var content string
			if err := dbusCall(y.obj, "ReadConfig", p).Store(&content); err != nil {
				y.showMessageModal("ReadConfig Failed", err.Error())
				return
			}
			y.showTextModal(p, tview.Escape(content))
		})
		form.AddButton("Cancel", func() { y.closeOverlay("form") })
		y.showFormModal("Inspect Config File", form, 68, 10)
	})

	return list, list, "[yellow]System Settings:[white] Enter Select setting | v View raw config | All changes preview diff before commit"
}

func listSystemTimezones() []string {
	const zoneDir = "/usr/share/zoneinfo"
	skipTop := map[string]bool{
		"posix": true, "right": true, "SystemV": true, "Etc": true,
	}
	seen := map[string]bool{"UTC": true}
	zones := []string{"UTC"}

	_ = filepath.WalkDir(zoneDir, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		rel, err := filepath.Rel(zoneDir, path)
		if err != nil || rel == "." {
			return nil
		}
		parts := strings.Split(rel, string(filepath.Separator))
		if d.IsDir() {
			if len(parts) == 1 && skipTop[parts[0]] {
				return filepath.SkipDir
			}
			return nil
		}
		if len(parts) < 2 {
			return nil
		}
		base := parts[len(parts)-1]
		if strings.HasSuffix(base, ".tab") || strings.HasSuffix(base, ".zi") || strings.HasPrefix(base, ".") {
			return nil
		}
		tz := filepath.ToSlash(rel)
		if !seen[tz] {
			seen[tz] = true
			zones = append(zones, tz)
		}
		return nil
	})

	if len(zones) <= 1 {
		for _, fallback := range []string{
			"Asia/Shanghai", "Asia/Tokyo", "Asia/Singapore", "Asia/Hong_Kong",
			"Asia/Taipei", "Asia/Seoul", "Europe/London", "Europe/Berlin",
			"America/New_York", "America/Los_Angeles", "Australia/Sydney",
		} {
			if !seen[fallback] {
				zones = append(zones, fallback)
			}
		}
	}
	sort.Strings(zones)
	return zones
}

func (y *yastApp) openTimezonePicker(current string) {
	allZones := listSystemTimezones()
	filtered := make([]string, 0, len(allZones))

	tzList := tview.NewList().
		ShowSecondaryText(false).
		SetHighlightFullLine(true)
	tzList.SetBorder(true)

	filterInput := tview.NewInputField().
		SetLabel(" Search timezone: ").
		SetFieldWidth(40)

	populate := func(query string) {
		tzList.Clear()
		filtered = filtered[:0]
		q := strings.ToLower(strings.TrimSpace(query))
		matchIdx := 0
		for _, z := range allZones {
			if q != "" && !strings.Contains(strings.ToLower(z), q) {
				continue
			}
			idx := len(filtered)
			filtered = append(filtered, z)
			label := z
			if z == current {
				label = z + "  (current)"
				matchIdx = idx
			}
			zone := z
			tzList.AddItem(label, "", 0, func() {
				y.closeOverlay("form")
				y.runTxModal("Set Timezone", "tui: set_timezone", []actionDef{{
					Type:   "semantic_config",
					Target: zone,
					Params: `{"verb":"set_timezone"}`,
				}}, y.refreshCurrentModule)
			})
		}
		tzList.SetTitle(fmt.Sprintf(" Select Timezone (%d / %d) — Tab/Down to list, Enter to apply, Esc cancel ", len(filtered), len(allZones)))
		if len(filtered) > 0 {
			tzList.SetCurrentItem(matchIdx)
		}
	}

	populate("")

	filterInput.SetChangedFunc(func(text string) {
		populate(text)
	})
	filterInput.SetDoneFunc(func(key tcell.Key) {
		switch key {
		case tcell.KeyEscape:
			y.closeOverlay("form")
		case tcell.KeyEnter, tcell.KeyTab, tcell.KeyDown:
			if len(filtered) > 0 {
				y.app.SetFocus(tzList)
			}
		}
	})

	tzList.SetInputCapture(func(ev *tcell.EventKey) *tcell.EventKey {
		switch ev.Key() {
		case tcell.KeyEscape:
			y.closeOverlay("form")
			return nil
		case tcell.KeyTab, tcell.KeyBacktab:
			y.app.SetFocus(filterInput)
			return nil
		}
		if ev.Rune() == '/' {
			y.app.SetFocus(filterInput)
			return nil
		}
		return ev
	})

	box := tview.NewFlex().SetDirection(tview.FlexRow).
		AddItem(filterInput, 1, 0, true).
		AddItem(tzList, 0, 1, false)

	y.pages.AddPage("form", y.centerBox(box, 72, 22), true, true)
	y.app.SetFocus(filterInput)
}

// --- 3. Services (systemd) ---

func renderServicesModule(y *yastApp) (tview.Primitive, tview.Primitive, string) {
	var raw string
	var allServices []svcEntry
	if err := dbusCall(y.obj, "ListServices").Store(&raw); err == nil {
		_ = json.Unmarshal([]byte(raw), &allServices)
	}
	sort.Slice(allServices, func(i, j int) bool {
		return allServices[i].Name < allServices[j].Name
	})

	filtered := append([]svcEntry(nil), allServices...)

	tbl := tview.NewTable().
		SetBorders(false).
		SetFixed(1, 0).
		SetSelectable(true, false)
	tbl.SetBorder(true)

	populate := func(query string) {
		tbl.Clear()
		setTableHeader(tbl, "STATE", "UNIT", "BOOT", "DESCRIPTION")
		q := strings.ToLower(strings.TrimSpace(query))
		filtered = filtered[:0]
		for _, s := range allServices {
			if q != "" &&
				!strings.Contains(strings.ToLower(s.Name), q) &&
				!strings.Contains(strings.ToLower(s.Description), q) {
				continue
			}
			filtered = append(filtered, s)
		}
		for i, s := range filtered {
			row := i + 1
			stateText := " ○ stopped "
			stateColor := tcell.ColorGray
			if s.Running {
				stateText = " ● running "
				stateColor = tcell.ColorGreen
			}
			bootText := " disabled "
			bootColor := tcell.ColorGray
			if s.Enabled {
				bootText = " enabled "
				bootColor = tcell.ColorAqua
			}
			if s.Masked {
				bootText = " masked "
				bootColor = tcell.ColorRed
			}
			desc := s.Description
			if desc == "" {
				desc = "—"
			}
			tbl.SetCell(row, 0, tview.NewTableCell(stateText).SetTextColor(stateColor))
			tbl.SetCell(row, 1, tview.NewTableCell(" "+s.Name+" ").SetTextColor(tcell.ColorWhite))
			tbl.SetCell(row, 2, tview.NewTableCell(bootText).SetTextColor(bootColor))
			tbl.SetCell(row, 3, tview.NewTableCell(" "+desc).SetTextColor(tcell.ColorLightGray).SetExpansion(1))
		}
		tbl.SetTitle(fmt.Sprintf(" Systemd Services (%d / %d) ", len(filtered), len(allServices)))
		if len(filtered) > 0 {
			tbl.Select(1, 0)
		}
	}

	filterInput := tview.NewInputField().
		SetLabel(" Filter: ").
		SetFieldWidth(36)
	filterInput.SetChangedFunc(func(text string) {
		populate(text)
	})
	filterInput.SetDoneFunc(func(key tcell.Key) {
		if key == tcell.KeyEnter || key == tcell.KeyEscape {
			y.app.SetFocus(tbl)
		}
	})

	populate("")

	selectedSvc := func() (svcEntry, bool) {
		row, _ := tbl.GetSelection()
		if row <= 0 || row-1 >= len(filtered) {
			return svcEntry{}, false
		}
		return filtered[row-1], true
	}

	toggleEnable := func(actType string) {
		s, ok := selectedSvc()
		if !ok {
			return
		}
		y.runTxModal(
			fmt.Sprintf("%s %s", strings.ToUpper(actType[:1])+actType[1:], s.Name),
			"tui: "+actType+" "+s.Name,
			[]actionDef{{Type: actType, Target: s.Name, Params: "{}"}},
			y.refreshCurrentModule,
		)
	}

	tbl.SetSelectedFunc(func(row, _ int) {
		s, ok := selectedSvc()
		if !ok {
			return
		}
		if s.Enabled {
			toggleEnable("disable")
		} else {
			toggleEnable("enable")
		}
	})

	tbl.SetInputCapture(func(ev *tcell.EventKey) *tcell.EventKey {
		switch ev.Rune() {
		case '/':
			y.app.SetFocus(filterInput)
			return nil
		case 'e':
			toggleEnable("enable")
			return nil
		case 'd':
			toggleEnable("disable")
			return nil
		case 'l':
			if err := dbusCall(y.obj, "DaemonReload").Store(); err != nil {
				y.showMessageModal("DaemonReload Failed", err.Error())
			} else {
				y.setStatus("[green]systemd daemon-reload completed.[white]")
				y.refreshCurrentModule()
			}
			return nil
		case 'n':
			y.openCreateServiceForm()
			return nil
		}
		return ev
	})

	actionBar := makeActionBar(
		actionBtn{"Enable (e)", func() { toggleEnable("enable") }},
		actionBtn{"Disable (d)", func() { toggleEnable("disable") }},
		actionBtn{"DaemonReload (l)", func() {
			if err := dbusCall(y.obj, "DaemonReload").Store(); err != nil {
				y.showMessageModal("DaemonReload Failed", err.Error())
			} else {
				y.setStatus("[green]systemd daemon-reload completed.[white]")
				y.refreshCurrentModule()
			}
		}},
		actionBtn{"+ New Unit (n)", func() { y.openCreateServiceForm() }},
	)

	layout := tview.NewFlex().SetDirection(tview.FlexRow).
		AddItem(filterInput, 1, 0, false).
		AddItem(tbl, 0, 1, true).
		AddItem(actionBar, 1, 0, false)

	return layout, tbl, "[yellow]Services:[white] Click row/buttons or use / Filter | Enter Toggle | e Enable | d Disable | l Reload | n New"
}

func (y *yastApp) openCreateServiceForm() {
	var name, desc, svcType, execStart, wantedBy string
	svcType = "simple"
	wantedBy = "multi-user.target"

	form := tview.NewForm()
	form.AddInputField("Unit Name", "", 36, nil, func(t string) { name = t })
	form.AddInputField("Description", "", 36, nil, func(t string) { desc = t })
	form.AddInputField("Type", svcType, 20, nil, func(t string) { svcType = t })
	form.AddInputField("ExecStart", "/usr/bin/", 36, nil, func(t string) { execStart = t })
	form.AddInputField("WantedBy", wantedBy, 36, nil, func(t string) { wantedBy = t })
	form.AddButton("Preview & Create", func() {
		n := strings.TrimSpace(name)
		if n == "" || strings.TrimSpace(execStart) == "" {
			return
		}
		if desc == "" {
			desc = strings.TrimSuffix(n, ".service") + " service"
		}
		unit := fmt.Sprintf("[Unit]\nDescription=%s\n\n[Service]\nType=%s\nExecStart=%s\n\n[Install]\nWantedBy=%s\n",
			desc, svcType, execStart, wantedBy)
		params := `{"content":"` + jsonEscape(unit) + `"}`
		y.closeOverlay("form")
		y.runTxModal("Create Service "+n, "tui: create_service "+n, []actionDef{{
			Type:   "create_service",
			Target: n,
			Params: params,
		}}, y.refreshCurrentModule)
	})
	form.AddButton("Cancel", func() { y.closeOverlay("form") })
	y.showFormModal("Create systemd Service", form, 68, 16)
}

// --- 4. Software & Updates ---

func renderSoftwareModule(y *yastApp) (tview.Primitive, tview.Primitive, string) {
	type instPkg struct {
		Name    string `json:"name"`
		Arch    string `json:"arch,omitempty"`
		Version string `json:"version"`
		Pinned  bool   `json:"pinned,omitempty"`
	}

	var installed []instPkg
	var updates []updateInfo
	var searchResults []pkgEntry
	instLoading := true
	updLoading := true
	mode := "installed" // "installed" | "updates" | "search"
	var filteredInst []instPkg

	banner := tview.NewTextView().SetDynamicColors(true)
	tbl := tview.NewTable().
		SetBorders(false).
		SetFixed(1, 0).
		SetSelectable(true, false)
	tbl.SetBorder(true)

	updateBanner := func() {
		offlineNote := ""
		if _, err := os.Stat("/var/lib/fmpm/offline-plan.json"); err == nil {
			offlineNote = "  [yellow::b][Offline update staged for @sre][::-]"
		}
		instBadge := fmt.Sprintf("%d", len(installed))
		if instLoading {
			instBadge = "..."
		}
		updBadge := fmt.Sprintf("%d", len(updates))
		if updLoading {
			updBadge = "..."
		}
		banner.SetText(fmt.Sprintf(" [aqua]Mode:[white] [1] Installed (%s)  [2] Updates (%s)  [3] Search (%d)%s",
			instBadge, updBadge, len(searchResults), offlineNote))
	}

	populate := func(filter string) {
		tbl.Clear()
		updateBanner()
		switch mode {
		case "installed":
			setTableHeader(tbl, "PACKAGE", "ARCH", "VERSION", "FLAGS")
			q := strings.ToLower(strings.TrimSpace(filter))
			filteredInst = filteredInst[:0]
			for _, p := range installed {
				if q != "" && !strings.Contains(strings.ToLower(p.Name), q) {
					continue
				}
				filteredInst = append(filteredInst, p)
			}
			for i, p := range filteredInst {
				row := i + 1
				flags := ""
				if p.Pinned {
					flags = "pinned"
				}
				tbl.SetCell(row, 0, tview.NewTableCell(" "+p.Name+" ").SetTextColor(tcell.ColorWhite))
				tbl.SetCell(row, 1, tview.NewTableCell(" "+p.Arch+" ").SetTextColor(tcell.ColorAqua))
				tbl.SetCell(row, 2, tview.NewTableCell(" "+p.Version+" ").SetTextColor(tcell.ColorGreen))
				tbl.SetCell(row, 3, tview.NewTableCell(" "+flags).SetTextColor(tcell.ColorYellow).SetExpansion(1))
			}
			tbl.SetTitle(fmt.Sprintf(" Installed Packages (%d / %d) ", len(filteredInst), len(installed)))
			if len(filteredInst) > 0 {
				tbl.Select(1, 0)
			}

		case "updates":
			setTableHeader(tbl, "CATEGORY", "PACKAGE", "NEW VERSION", "SUMMARY")
			for i, u := range updates {
				row := i + 1
				catColor := tcell.ColorWhite
				switch u.Category {
				case "security":
					catColor = tcell.ColorRed
				case "kernel":
					catColor = tcell.ColorYellow
				}
				tbl.SetCell(row, 0, tview.NewTableCell(" "+u.Category+" ").SetTextColor(catColor))
				tbl.SetCell(row, 1, tview.NewTableCell(" "+u.Name+" ").SetTextColor(tcell.ColorWhite))
				tbl.SetCell(row, 2, tview.NewTableCell(" "+u.Version+" ").SetTextColor(tcell.ColorGreen))
				tbl.SetCell(row, 3, tview.NewTableCell(" "+u.Summary).SetTextColor(tcell.ColorLightGray).SetExpansion(1))
			}
			tbl.SetTitle(fmt.Sprintf(" Pending Updates (%d) ", len(updates)))
			if len(updates) > 0 {
				tbl.Select(1, 0)
			}

		case "search":
			setTableHeader(tbl, "PACKAGE", "ARCH", "VERSION", "DESCRIPTION")
			for i, p := range searchResults {
				row := i + 1
				tbl.SetCell(row, 0, tview.NewTableCell(" "+p.Name+" ").SetTextColor(tcell.ColorWhite))
				tbl.SetCell(row, 1, tview.NewTableCell(" "+p.Architecture+" ").SetTextColor(tcell.ColorAqua))
				tbl.SetCell(row, 2, tview.NewTableCell(" "+p.Version+" ").SetTextColor(tcell.ColorGreen))
				tbl.SetCell(row, 3, tview.NewTableCell(" "+p.Description).SetTextColor(tcell.ColorLightGray).SetExpansion(1))
			}
			tbl.SetTitle(fmt.Sprintf(" Repository Search Results (%d) ", len(searchResults)))
			if len(searchResults) > 0 {
				tbl.Select(1, 0)
			}
		}
	}

	filterInput := tview.NewInputField().
		SetLabel(" Filter / Search: ").
		SetFieldWidth(36)
	filterInput.SetChangedFunc(func(text string) {
		if mode == "installed" {
			populate(text)
		}
	})
	filterInput.SetDoneFunc(func(key tcell.Key) {
		if key == tcell.KeyEnter && mode == "search" {
			q := strings.TrimSpace(filterInput.GetText())
			if q != "" {
				var raw string
				if err := dbusCall(y.obj, "SearchPackages", q).Store(&raw); err != nil {
					y.setStatus("[red]Search failed: " + tview.Escape(err.Error()) + "[white]")
				} else {
					searchResults = nil
					_ = json.Unmarshal([]byte(raw), &searchResults)
					populate("")
				}
			}
			y.app.SetFocus(tbl)
			return
		}
		if key == tcell.KeyEnter || key == tcell.KeyEscape {
			y.app.SetFocus(tbl)
		}
	})

	populate("")

	// Load installed packages & updates asynchronously so switching to Software
	// never blocks the tview event loop (GetUpdates may contact PackageKit/repos).
	go func() {
		var instRaw string
		var loaded []instPkg
		if err := dbusCall(y.obj, "ListInstalledPackages").Store(&instRaw); err == nil {
			_ = json.Unmarshal([]byte(instRaw), &loaded)
			sort.Slice(loaded, func(i, j int) bool {
				return loaded[i].Name < loaded[j].Name
			})
		}
		y.app.QueueUpdateDraw(func() {
			installed = loaded
			instLoading = false
			populate(filterInput.GetText())
		})
	}()
	go func() {
		var updRaw string
		var loaded []updateInfo
		if err := dbusCall(y.obj, "GetUpdates").Store(&updRaw); err == nil {
			_ = json.Unmarshal([]byte(updRaw), &loaded)
		}
		y.app.QueueUpdateDraw(func() {
			updates = loaded
			updLoading = false
			populate(filterInput.GetText())
		})
	}()

	showPkgDetails := func(name string) {
		var raw string
		if err := dbusCall(y.obj, "PackageDetails", name).Store(&raw); err != nil {
			if err2 := dbusCall(y.obj, "PackageInfo", name).Store(&raw); err2 != nil {
				y.showMessageModal("Package Info Failed", err2.Error())
				return
			}
		}
		var pretty map[string]any
		if json.Unmarshal([]byte(raw), &pretty) == nil {
			out, _ := json.MarshalIndent(pretty, "", "  ")
			y.showTextModal("Package: "+name, tview.Escape(string(out)))
			return
		}
		y.showTextModal("Package: "+name, tview.Escape(raw))
	}

	tbl.SetSelectedFunc(func(row, _ int) {
		if row <= 0 {
			return
		}
		switch mode {
		case "installed":
			if row-1 < len(filteredInst) {
				showPkgDetails(filteredInst[row-1].Name)
			}
		case "updates":
			if row-1 < len(updates) {
				showPkgDetails(updates[row-1].Name)
			}
		case "search":
			if row-1 < len(searchResults) {
				showPkgDetails(searchResults[row-1].Name)
			}
		}
	})

	applyUpdates := func(securityOnly bool) {
		var actions []actionDef
		for _, u := range updates {
			if securityOnly && u.Category != "security" {
				continue
			}
			actions = append(actions, actionDef{Type: "install", Target: u.Name, Params: "{}"})
		}
		if len(actions) == 0 {
			y.setStatus("[yellow]No matching updates to apply.[white]")
			return
		}
		title := fmt.Sprintf("Apply %d Update(s)", len(actions))
		reason := "tui: system update"
		if securityOnly {
			title = fmt.Sprintf("Apply %d Security Update(s)", len(actions))
			reason = "tui: security updates"
		}
		y.runTxModal(title, reason, actions, y.refreshCurrentModule)
	}

	tbl.SetInputCapture(func(ev *tcell.EventKey) *tcell.EventKey {
		row, _ := tbl.GetSelection()
		switch ev.Rune() {
		case '1':
			mode = "installed"
			populate(filterInput.GetText())
			return nil
		case '2':
			mode = "updates"
			populate("")
			return nil
		case '3':
			mode = "search"
			populate("")
			y.app.SetFocus(filterInput)
			return nil
		case '/':
			y.app.SetFocus(filterInput)
			return nil
		case 'i':
			if mode == "search" && row > 0 && row-1 < len(searchResults) {
				pkg := searchResults[row-1].Name
				y.runTxModal("Install "+pkg, "tui: install "+pkg, []actionDef{{
					Type: "install", Target: pkg, Params: "{}",
				}}, y.refreshCurrentModule)
				return nil
			}
			// Prompt for package name directly
			var pkg string
			form := tview.NewForm()
			form.AddInputField("Package Name", "", 36, nil, func(t string) { pkg = t })
			form.AddButton("Preview & Install", func() {
				p := strings.TrimSpace(pkg)
				if p == "" {
					return
				}
				y.closeOverlay("form")
				y.runTxModal("Install "+p, "tui: install "+p, []actionDef{{
					Type: "install", Target: p, Params: "{}",
				}}, y.refreshCurrentModule)
			})
			form.AddButton("Cancel", func() { y.closeOverlay("form") })
			y.showFormModal("Install Package", form, 60, 10)
			return nil
		case 'x':
			if mode == "installed" && row > 0 && row-1 < len(filteredInst) {
				pkg := filteredInst[row-1].Name
				y.runTxModal("Remove "+pkg, "tui: remove "+pkg, []actionDef{{
					Type: "remove", Target: pkg, Params: "{}",
				}}, y.refreshCurrentModule)
			}
			return nil
		case 'u':
			applyUpdates(false)
			return nil
		case 'S':
			applyUpdates(true)
			return nil
		}
		return ev
	})

	actionBar := makeActionBar(
		actionBtn{"Installed (1)", func() { mode = "installed"; populate(filterInput.GetText()); y.app.SetFocus(tbl) }},
		actionBtn{"Updates (2)", func() { mode = "updates"; populate(""); y.app.SetFocus(tbl) }},
		actionBtn{"Search (3)", func() { mode = "search"; populate(""); y.app.SetFocus(filterInput) }},
		actionBtn{"+ Install (i)", func() {
			row, _ := tbl.GetSelection()
			if mode == "search" && row > 0 && row-1 < len(searchResults) {
				pkg := searchResults[row-1].Name
				y.runTxModal("Install "+pkg, "tui: install "+pkg, []actionDef{{Type: "install", Target: pkg, Params: "{}"}}, y.refreshCurrentModule)
				return
			}
			var pkg string
			form := tview.NewForm()
			form.AddInputField("Package Name", "", 36, nil, func(t string) { pkg = t })
			form.AddButton("Preview & Install", func() {
				p := strings.TrimSpace(pkg)
				if p == "" {
					return
				}
				y.closeOverlay("form")
				y.runTxModal("Install "+p, "tui: install "+p, []actionDef{{Type: "install", Target: p, Params: "{}"}}, y.refreshCurrentModule)
			})
			form.AddButton("Cancel", func() { y.closeOverlay("form") })
			y.showFormModal("Install Package", form, 60, 10)
		}},
		actionBtn{"- Remove (x)", func() {
			row, _ := tbl.GetSelection()
			if mode == "installed" && row > 0 && row-1 < len(filteredInst) {
				pkg := filteredInst[row-1].Name
				y.runTxModal("Remove "+pkg, "tui: remove "+pkg, []actionDef{{Type: "remove", Target: pkg, Params: "{}"}}, y.refreshCurrentModule)
			}
		}},
		actionBtn{"Update All (u)", func() { applyUpdates(false) }},
	)

	layout := tview.NewFlex().SetDirection(tview.FlexRow).
		AddItem(banner, 1, 0, false).
		AddItem(filterInput, 1, 0, false).
		AddItem(tbl, 0, 1, true).
		AddItem(actionBar, 1, 0, false)

	return layout, tbl, "[yellow]Software:[white] Click tabs/buttons or 1/2/3 Switch | / Filter | Enter Info | i Install | x Remove | u Update"
}

// --- 5. Repositories ---

func renderReposModule(y *yastApp) (tview.Primitive, tview.Primitive, string) {
	var repos []repoEntry
	var raw string
	if err := dbusCall(y.obj, "RepoList").Store(&raw); err == nil {
		_ = json.Unmarshal([]byte(raw), &repos)
	}

	tbl := tview.NewTable().
		SetBorders(false).
		SetFixed(1, 0).
		SetSelectable(true, false)
	tbl.SetBorder(true).SetTitle(fmt.Sprintf(" Configured Repositories (%d) ", len(repos)))
	setTableHeader(tbl, "NAME", "PRIORITY", "URL")

	for i, r := range repos {
		row := i + 1
		tbl.SetCell(row, 0, tview.NewTableCell(" "+r.Name+" ").SetTextColor(tcell.ColorWhite))
		tbl.SetCell(row, 1, tview.NewTableCell(fmt.Sprintf(" %d ", r.Priority)).SetTextColor(tcell.ColorAqua))
		tbl.SetCell(row, 2, tview.NewTableCell(" "+r.URL).SetTextColor(tcell.ColorLightGray).SetExpansion(1))
	}
	if len(repos) > 0 {
		tbl.Select(1, 0)
	}

	tbl.SetInputCapture(func(ev *tcell.EventKey) *tcell.EventKey {
		switch ev.Rune() {
		case 'a':
			var name, url string
			prioStr := "50"
			form := tview.NewForm()
			form.AddInputField("Name", "", 30, nil, func(t string) { name = t })
			form.AddInputField("URL", "https://", 44, nil, func(t string) { url = t })
			form.AddInputField("Priority", prioStr, 10, nil, func(t string) { prioStr = t })
			form.AddButton("Add", func() {
				n := strings.TrimSpace(name)
				u := strings.TrimSpace(url)
				p, err := strconv.Atoi(strings.TrimSpace(prioStr))
				if n == "" || u == "" || err != nil {
					return
				}
				y.closeOverlay("form")
				if err := dbusCall(y.obj, "RepoAdd", n, u, int32(p)).Store(); err != nil {
					y.showMessageModal("Add Repository Failed", err.Error())
					return
				}
				y.setStatus("[green]Repository added: " + tview.Escape(n) + "[white]")
				y.refreshCurrentModule()
			})
			form.AddButton("Cancel", func() { y.closeOverlay("form") })
			y.showFormModal("Add Repository", form, 68, 12)
			return nil
		case 'd':
			row, _ := tbl.GetSelection()
			if row <= 0 || row-1 >= len(repos) {
				return nil
			}
			target := repos[row-1].Name
			y.showConfirmModal("Remove Repository", "Remove repository "+target+"?", "Remove", func() {
				if err := dbusCall(y.obj, "RepoRemove", target).Store(); err != nil {
					y.showMessageModal("Remove Repository Failed", err.Error())
					return
				}
				y.setStatus("[green]Repository removed: " + tview.Escape(target) + "[white]")
				y.refreshCurrentModule()
			})
			return nil
		case 's':
			if err := dbusCall(y.obj, "RepoSync").Store(); err != nil {
				y.showMessageModal("Sync Failed", err.Error())
				return nil
			}
			y.setStatus("[green]All repositories synced.[white]")
			return nil
		}
		return ev
	})

	repoBar := makeActionBar(
		actionBtn{"+ Add Repo (a)", func() {
			tbl.InputHandler()(tcell.NewEventKey(tcell.KeyRune, 'a', tcell.ModNone), func(p tview.Primitive) { y.app.SetFocus(p) })
		}},
		actionBtn{"- Remove (d)", func() {
			tbl.InputHandler()(tcell.NewEventKey(tcell.KeyRune, 'd', tcell.ModNone), func(p tview.Primitive) { y.app.SetFocus(p) })
		}},
		actionBtn{"Sync All (s)", func() {
			tbl.InputHandler()(tcell.NewEventKey(tcell.KeyRune, 's', tcell.ModNone), func(p tview.Primitive) { y.app.SetFocus(p) })
		}},
	)
	layout := tview.NewFlex().SetDirection(tview.FlexRow).
		AddItem(tbl, 0, 1, true).
		AddItem(repoBar, 1, 0, false)
	return layout, tbl, "[yellow]Repositories:[white] Click buttons or a Add Repo | d Remove Selected | s Sync All"
}

// --- 6. Bootloader (systemd-boot) ---

func renderBootModule(y *yastApp) (tview.Primitive, tview.Primitive, string) {
	type bootEntry struct {
		ID      string `json:"id"`
		Title   string `json:"title"`
		Linux   string `json:"linux"`
		Default bool   `json:"default"`
	}
	var entries []bootEntry
	var raw string
	if err := dbusCall(y.obj, "BootList").Store(&raw); err == nil {
		_ = json.Unmarshal([]byte(raw), &entries)
	}

	tbl := tview.NewTable().
		SetBorders(false).
		SetFixed(1, 0).
		SetSelectable(true, false)
	tbl.SetBorder(true).SetTitle(fmt.Sprintf(" Bootloader Entries (systemd-boot, %d) ", len(entries)))
	setTableHeader(tbl, "DEFAULT", "TITLE", "ENTRY ID", "KERNEL")

	for i, e := range entries {
		row := i + 1
		mark := "   "
		markColor := tcell.ColorGray
		if e.Default {
			mark = " * "
			markColor = tcell.ColorGreen
		}
		tbl.SetCell(row, 0, tview.NewTableCell(mark).SetTextColor(markColor))
		tbl.SetCell(row, 1, tview.NewTableCell(" "+e.Title+" ").SetTextColor(tcell.ColorWhite))
		tbl.SetCell(row, 2, tview.NewTableCell(" "+e.ID+" ").SetTextColor(tcell.ColorAqua))
		tbl.SetCell(row, 3, tview.NewTableCell(" "+e.Linux).SetTextColor(tcell.ColorLightGray).SetExpansion(1))
	}
	if len(entries) > 0 {
		tbl.Select(1, 0)
	}

	setBoot := func(once bool) {
		row, _ := tbl.GetSelection()
		if row <= 0 || row-1 >= len(entries) {
			return
		}
		e := entries[row-1]
		modeLabel := "permanent default"
		if once {
			modeLabel = "next boot only (oneshot)"
		}
		y.showConfirmModal("Update Boot Entry",
			fmt.Sprintf("Set %s (%s) as %s?", e.Title, e.ID, modeLabel),
			"Apply",
			func() {
				if err := dbusCall(y.obj, "BootSetDefault", e.ID, once).Store(); err != nil {
					y.showMessageModal("BootSetDefault Failed", err.Error())
					return
				}
				y.setStatus(fmt.Sprintf("[green]Boot entry %s set as %s.[white]", tview.Escape(e.ID), modeLabel))
				y.refreshCurrentModule()
			})
	}

	tbl.SetSelectedFunc(func(row, _ int) { setBoot(false) })
	tbl.SetInputCapture(func(ev *tcell.EventKey) *tcell.EventKey {
		switch ev.Rune() {
		case 'd':
			setBoot(false)
			return nil
		case 'o':
			setBoot(true)
			return nil
		}
		return ev
	})

	bootBar := makeActionBar(
		actionBtn{"Set Default (d)", func() { setBoot(false) }},
		actionBtn{"Boot Once (o)", func() { setBoot(true) }},
	)
	layout := tview.NewFlex().SetDirection(tview.FlexRow).
		AddItem(tbl, 0, 1, true).
		AddItem(bootBar, 1, 0, false)
	return layout, tbl, "[yellow]Bootloader:[white] Click buttons or Enter/d Set Default | o Boot Once Next Reboot"
}

// --- 7. Network ---

func renderNetworkModule(y *yastApp) (tview.Primitive, tview.Primitive, string) {
	var st netStatus
	var raw string
	netErr := dbusCall(y.obj, "NetworkStatus").Store(&raw)
	if netErr == nil {
		_ = json.Unmarshal([]byte(raw), &st)
	}

	banner := tview.NewTextView().SetDynamicColors(true)
	wifiState := "[red]OFF[white]"
	if st.WirelessEnabled {
		wifiState = "[green]ON[white]"
	}
	if netErr != nil {
		banner.SetText(" [red]NetworkStatus unavailable: " + tview.Escape(netErr.Error()) + "[white]")
	} else {
		banner.SetText(fmt.Sprintf(" [yellow]Wi-Fi Radio:[white] %s   [gray](press 'w' to toggle, 's' to scan)[white]", wifiState))
	}

	tbl := tview.NewTable().
		SetBorders(false).
		SetFixed(1, 0).
		SetSelectable(true, false)
	tbl.SetBorder(true).SetTitle(fmt.Sprintf(" Network Interfaces (%d) ", len(st.Devices)))
	setTableHeader(tbl, "INTERFACE", "TYPE", "STATE", "DRIVER")

	for i, d := range st.Devices {
		row := i + 1
		stColor := tcell.ColorGray
		if strings.Contains(strings.ToLower(d.State), "connect") || strings.Contains(strings.ToLower(d.State), "activated") {
			stColor = tcell.ColorGreen
		}
		tbl.SetCell(row, 0, tview.NewTableCell(" "+d.Interface+" ").SetTextColor(tcell.ColorWhite))
		tbl.SetCell(row, 1, tview.NewTableCell(" "+d.Type+" ").SetTextColor(tcell.ColorAqua))
		tbl.SetCell(row, 2, tview.NewTableCell(" "+d.State+" ").SetTextColor(stColor))
		tbl.SetCell(row, 3, tview.NewTableCell(" "+d.Driver).SetTextColor(tcell.ColorLightGray).SetExpansion(1))
	}
	if len(st.Devices) > 0 {
		tbl.Select(1, 0)
	}

	tbl.SetInputCapture(func(ev *tcell.EventKey) *tcell.EventKey {
		switch ev.Rune() {
		case 'w':
			next := !st.WirelessEnabled
			if err := dbusCall(y.obj, "NetworkWifiPower", next).Store(); err != nil {
				y.showMessageModal("Wi-Fi Toggle Failed", err.Error())
				return nil
			}
			y.setStatus(fmt.Sprintf("[green]Wi-Fi radio set to %v.[white]", next))
			y.refreshCurrentModule()
			return nil
		case 's':
			if err := dbusCall(y.obj, "NetworkScan").Store(); err != nil {
				y.showMessageModal("Wi-Fi Scan Failed", err.Error())
				return nil
			}
			y.setStatus("[green]Wi-Fi scan requested.[white]")
			return nil
		}
		return ev
	})

	netBar := makeActionBar(
		actionBtn{"Toggle Wi-Fi (w)", func() {
			tbl.InputHandler()(tcell.NewEventKey(tcell.KeyRune, 'w', tcell.ModNone), func(p tview.Primitive) { y.app.SetFocus(p) })
		}},
		actionBtn{"Scan Wi-Fi (s)", func() {
			tbl.InputHandler()(tcell.NewEventKey(tcell.KeyRune, 's', tcell.ModNone), func(p tview.Primitive) { y.app.SetFocus(p) })
		}},
	)
	layout := tview.NewFlex().SetDirection(tview.FlexRow).
		AddItem(banner, 1, 0, false).
		AddItem(tbl, 0, 1, true).
		AddItem(netBar, 1, 0, false)

	return layout, tbl, "[yellow]Network:[white] Click buttons or w Toggle Wi-Fi | s Scan Wi-Fi | F5 Refresh"
}

// --- 8. Snapshots (Btrfs) ---

func renderSnapshotsModule(y *yastApp) (tview.Primitive, tview.Primitive, string) {
	type snap struct {
		ID          string `json:"id"`
		Description string `json:"description"`
		Subvol      string `json:"subvol"`
		CreatedAt   string `json:"created_at"`
		ReadOnly    bool   `json:"read_only"`
	}
	var snaps []snap
	var raw string
	if err := dbusCall(y.obj, "ListSnapshots").Store(&raw); err == nil {
		_ = json.Unmarshal([]byte(raw), &snaps)
	}

	tbl := tview.NewTable().
		SetBorders(false).
		SetFixed(1, 0).
		SetSelectable(true, false)
	tbl.SetBorder(true).SetTitle(fmt.Sprintf(" Btrfs Snapshots (%d) ", len(snaps)))
	setTableHeader(tbl, "ID", "CREATED", "MODE", "DESCRIPTION")

	for i, s := range snaps {
		row := i + 1
		mode := "rw"
		if s.ReadOnly {
			mode = "ro"
		}
		tbl.SetCell(row, 0, tview.NewTableCell(" "+s.ID+" ").SetTextColor(tcell.ColorAqua))
		tbl.SetCell(row, 1, tview.NewTableCell(" "+compactTime(s.CreatedAt)+" ").SetTextColor(tcell.ColorWhite))
		tbl.SetCell(row, 2, tview.NewTableCell(" "+mode+" ").SetTextColor(tcell.ColorYellow))
		tbl.SetCell(row, 3, tview.NewTableCell(" "+s.Description).SetTextColor(tcell.ColorLightGray).SetExpansion(1))
	}
	if len(snaps) > 0 {
		tbl.Select(1, 0)
	}

	selectedSnap := func() (snap, bool) {
		row, _ := tbl.GetSelection()
		if row <= 0 || row-1 >= len(snaps) {
			return snap{}, false
		}
		return snaps[row-1], true
	}

	inspectSnap := func() {
		s, ok := selectedSnap()
		if !ok {
			return
		}
		var info string
		if err := dbusCall(y.obj, "GetSnapshotInfo", s.ID).Store(&info); err != nil {
			y.showMessageModal("Snapshot Info Failed", err.Error())
			return
		}
		var pretty map[string]any
		if json.Unmarshal([]byte(info), &pretty) == nil {
			out, _ := json.MarshalIndent(pretty, "", "  ")
			y.showTextModal("Snapshot "+s.ID, tview.Escape(string(out)))
			return
		}
		y.showTextModal("Snapshot "+s.ID, tview.Escape(info))
	}

	tbl.SetSelectedFunc(func(row, _ int) { inspectSnap() })
	tbl.SetInputCapture(func(ev *tcell.EventKey) *tcell.EventKey {
		switch ev.Rune() {
		case 'c':
			desc := "manual snapshot"
			form := tview.NewForm()
			form.AddInputField("Description", desc, 40, nil, func(t string) { desc = t })
			form.AddButton("Create", func() {
				d := strings.TrimSpace(desc)
				if d == "" {
					d = "manual snapshot"
				}
				y.closeOverlay("form")
				var id string
				if err := dbusCall(y.obj, "CreateSnapshot", d).Store(&id); err != nil {
					y.showMessageModal("Create Snapshot Failed", err.Error())
					return
				}
				y.setStatus("[green]Snapshot created: " + tview.Escape(id) + "[white]")
				y.refreshCurrentModule()
			})
			form.AddButton("Cancel", func() { y.closeOverlay("form") })
			y.showFormModal("Create Btrfs Snapshot", form, 64, 10)
			return nil
		case 'i':
			inspectSnap()
			return nil
		case 'd':
			s, ok := selectedSnap()
			if !ok {
				return nil
			}
			y.showConfirmModal("Delete Snapshot",
				fmt.Sprintf("Permanently delete snapshot %s (%s)?", s.ID, s.Description),
				"Delete",
				func() {
					if err := dbusCall(y.obj, "DeleteSnapshot", s.ID).Store(); err != nil {
						y.showMessageModal("Delete Snapshot Failed", err.Error())
						return
					}
					y.setStatus("[green]Snapshot deleted: " + tview.Escape(s.ID) + "[white]")
					y.refreshCurrentModule()
				})
			return nil
		case 'r':
			s, ok := selectedSnap()
			if !ok {
				return nil
			}
			y.showConfirmModal("Rollback Snapshot",
				fmt.Sprintf("Roll back to snapshot %s?\n\nNote: For full active rootfs rollback, booting into SRE (@sre) is recommended.", s.ID),
				"Rollback",
				func() {
					if err := dbusCall(y.obj, "RollbackSnapshot", s.ID).Store(); err != nil {
						y.showMessageModal("Rollback Snapshot Failed", err.Error())
						return
					}
					y.setStatus("[green]Snapshot rolled back: " + tview.Escape(s.ID) + "[white]")
					y.refreshCurrentModule()
				})
			return nil
		}
		return ev
	})

	snapBar := makeActionBar(
		actionBtn{"+ Create (c)", func() {
			tbl.InputHandler()(tcell.NewEventKey(tcell.KeyRune, 'c', tcell.ModNone), func(p tview.Primitive) { y.app.SetFocus(p) })
		}},
		actionBtn{"Info (i)", func() { inspectSnap() }},
		actionBtn{"Rollback (r)", func() {
			tbl.InputHandler()(tcell.NewEventKey(tcell.KeyRune, 'r', tcell.ModNone), func(p tview.Primitive) { y.app.SetFocus(p) })
		}},
		actionBtn{"- Delete (d)", func() {
			tbl.InputHandler()(tcell.NewEventKey(tcell.KeyRune, 'd', tcell.ModNone), func(p tview.Primitive) { y.app.SetFocus(p) })
		}},
	)
	layout := tview.NewFlex().SetDirection(tview.FlexRow).
		AddItem(tbl, 0, 1, true).
		AddItem(snapBar, 1, 0, false)
	return layout, tbl, "[yellow]Snapshots:[white] Click buttons or c Create | Enter/i Info | r Rollback | d Delete"
}

// --- 9. Transactions & Audit Log ---

func renderHistoryModule(y *yastApp) (tview.Primitive, tview.Primitive, string) {
	var txs []rawTx
	var raw string
	if err := dbusCall(y.obj, "History").Store(&raw); err == nil {
		_ = json.Unmarshal([]byte(raw), &txs)
	}

	tbl := tview.NewTable().
		SetBorders(false).
		SetFixed(1, 0).
		SetSelectable(true, false)
	tbl.SetBorder(true).SetTitle(fmt.Sprintf(" Transaction Journal (%d) ", len(txs)))
	setTableHeader(tbl, "ID", "TIME", "STATUS", "ACTIONS", "REASON")

	for i, tx := range txs {
		row := i + 1
		stColor := tcell.ColorWhite
		switch tx.Status {
		case "committed":
			stColor = tcell.ColorGreen
		case "failed":
			stColor = tcell.ColorRed
		case "rolled_back":
			stColor = tcell.ColorYellow
		case "cancelled":
			stColor = tcell.ColorGray
		}
		actSummary := fmt.Sprintf("%d action(s)", len(tx.Actions))
		if len(tx.Actions) > 0 {
			actSummary = tx.Actions[0].Type + " " + tx.Actions[0].Target
			if len(tx.Actions) > 1 {
				actSummary += fmt.Sprintf(" (+%d)", len(tx.Actions)-1)
			}
		}
		tbl.SetCell(row, 0, tview.NewTableCell(" "+tx.ID+" ").SetTextColor(tcell.ColorAqua))
		tbl.SetCell(row, 1, tview.NewTableCell(" "+compactTime(tx.CreatedAt)+" ").SetTextColor(tcell.ColorWhite))
		tbl.SetCell(row, 2, tview.NewTableCell(" "+tx.Status+" ").SetTextColor(stColor))
		tbl.SetCell(row, 3, tview.NewTableCell(" "+actSummary+" ").SetTextColor(tcell.ColorWhite))
		tbl.SetCell(row, 4, tview.NewTableCell(" "+tx.Reason).SetTextColor(tcell.ColorLightGray).SetExpansion(1))
	}
	if len(txs) > 0 {
		tbl.Select(1, 0)
	}

	selectedTx := func() (rawTx, bool) {
		row, _ := tbl.GetSelection()
		if row <= 0 || row-1 >= len(txs) {
			return rawTx{}, false
		}
		return txs[row-1], true
	}

	showDiff := func() {
		tx, ok := selectedTx()
		if !ok {
			return
		}
		var diffRaw string
		if err := dbusCall(y.obj, "DiffTransaction", tx.ID).Store(&diffRaw); err != nil {
			y.showMessageModal("DiffTransaction Failed", err.Error())
			return
		}
		rendered, _ := renderDiffTview(diffRaw)
		y.showTextModal("Transaction Diff: "+tx.ID, rendered)
	}

	tbl.SetSelectedFunc(func(row, _ int) { showDiff() })
	tbl.SetInputCapture(func(ev *tcell.EventKey) *tcell.EventKey {
		switch ev.Rune() {
		case 'd':
			showDiff()
			return nil
		case 'i':
			tx, ok := selectedTx()
			if !ok {
				return nil
			}
			var detail string
			if err := dbusCall(y.obj, "GetTransaction", tx.ID).Store(&detail); err != nil {
				y.showMessageModal("GetTransaction Failed", err.Error())
				return nil
			}
			var pretty map[string]any
			if json.Unmarshal([]byte(detail), &pretty) == nil {
				out, _ := json.MarshalIndent(pretty, "", "  ")
				y.showTextModal("Transaction "+tx.ID, tview.Escape(string(out)))
			} else {
				y.showTextModal("Transaction "+tx.ID, tview.Escape(detail))
			}
			return nil
		case 'r':
			tx, ok := selectedTx()
			if !ok {
				return nil
			}
			if tx.Status != "committed" {
				y.setStatus("[yellow]Only committed transactions can be rolled back.[white]")
				return nil
			}
			y.showConfirmModal("Rollback Transaction",
				fmt.Sprintf("Roll back committed transaction %s?", tx.ID),
				"Rollback",
				func() {
					if err := dbusCall(y.obj, "Rollback", tx.ID).Store(); err != nil {
						y.showMessageModal("Rollback Failed", err.Error())
						return
					}
					y.setStatus("[green]Transaction rolled back: " + tview.Escape(tx.ID) + "[white]")
					y.refreshCurrentModule()
				})
			return nil
		case 'p':
			daysStr := "30"
			form := tview.NewForm()
			form.AddInputField("Older than (days)", daysStr, 10, nil, func(t string) { daysStr = t })
			form.AddButton("Purge", func() {
				days, err := strconv.Atoi(strings.TrimSpace(daysStr))
				if err != nil || days < 1 {
					return
				}
				y.closeOverlay("form")
				var n int64
				if err := dbusCall(y.obj, "PurgeHistory", int32(days)).Store(&n); err != nil {
					y.showMessageModal("Purge Failed", err.Error())
					return
				}
				y.setStatus(fmt.Sprintf("[green]Purged %d transaction(s).[white]", n))
				y.refreshCurrentModule()
			})
			form.AddButton("Cancel", func() { y.closeOverlay("form") })
			y.showFormModal("Purge Transaction History", form, 54, 10)
			return nil
		}
		return ev
	})

	txBar := makeActionBar(
		actionBtn{"View Diff (d)", func() { showDiff() }},
		actionBtn{"Raw JSON (i)", func() {
			tbl.InputHandler()(tcell.NewEventKey(tcell.KeyRune, 'i', tcell.ModNone), func(p tview.Primitive) { y.app.SetFocus(p) })
		}},
		actionBtn{"Rollback (r)", func() {
			tbl.InputHandler()(tcell.NewEventKey(tcell.KeyRune, 'r', tcell.ModNone), func(p tview.Primitive) { y.app.SetFocus(p) })
		}},
		actionBtn{"Purge Old (p)", func() {
			tbl.InputHandler()(tcell.NewEventKey(tcell.KeyRune, 'p', tcell.ModNone), func(p tview.Primitive) { y.app.SetFocus(p) })
		}},
	)
	layout := tview.NewFlex().SetDirection(tview.FlexRow).
		AddItem(tbl, 0, 1, true).
		AddItem(txBar, 1, 0, false)
	return layout, tbl, "[yellow]Transactions:[white] Click buttons or Enter/d Diff | i Raw JSON | r Rollback | p Purge"
}
