package commands

import (
	"encoding/json"
	"fmt"
	"os"

	"github.com/godbus/dbus/v5"
)

type pkgEntry struct {
	Name         string `json:"name"`
	Version      string `json:"version"`
	Architecture string `json:"architecture"`
	Description  string `json:"description"`
	Repository   string `json:"repository"`
	Impact       string `json:"impact,omitempty"`
}

func handlePackageSearch(conn *dbus.Conn, obj dbus.BusObject, args []string) {
	if len(args) < 1 {
		Fatal("usage: sysman package search <query>")
	}
	query := args[0]

	var raw string
	err := obj.Call(Iface+".SearchPackages", 0, query).Store(&raw)
	if err != nil {
		Fatal("error: %v", err)
	}
	var pkgs []pkgEntry
	if err := json.Unmarshal([]byte(raw), &pkgs); err != nil {
		Fatal("error: %v", err)
	}
	if len(pkgs) == 0 {
		fmt.Println("  no packages found")
		return
	}
	for _, p := range pkgs {
		desc := p.Description
		if desc == "" || desc == "common package (simulated)" {
			desc = "—"
		}
		label := p.Name
		if p.Architecture != "" {
			label += ":" + p.Architecture
		}
		fmt.Fprintf(os.Stdout, "  %-34s %-12s %s\n", label, p.Version, desc)
	}
	fmt.Fprintf(os.Stderr, "\n  %d packages found\n", len(pkgs))
}

func handlePackageInfo(conn *dbus.Conn, obj dbus.BusObject, args []string) {
	if len(args) < 1 {
		Fatal("usage: sysman package info <name>")
	}
	name := args[0]

	var raw string
	err := obj.Call(Iface+".PackageInfo", 0, name).Store(&raw)
	if err != nil {
		Fatal("error: %v", err)
	}
	var info pkgEntry
	if err := json.Unmarshal([]byte(raw), &info); err != nil {
		Fatal("error: %v", err)
	}
	fmt.Printf("  Name:        %s\n", info.Name)
	fmt.Printf("  Version:     %s\n", info.Version)
	if info.Architecture != "" {
		fmt.Printf("  Architecture: %s\n", info.Architecture)
	}
	if info.Description != "" {
		fmt.Printf("  Description: %s\n", info.Description)
	}
	fmt.Printf("  Repository:  %s\n", info.Repository)
	if info.Impact != "" && info.Impact != "none" {
		fmt.Printf("  Impact:      %s\n", info.Impact)
	}
}

func handlePackageShow(conn *dbus.Conn, obj dbus.BusObject, args []string) {
	if len(args) < 1 {
		Fatal("usage: sysman package show <name>")
	}
	name := args[0]

	var raw string
	if err := obj.Call(Iface+".PackageDetails", 0, name).Store(&raw); err != nil {
		Fatal("error: %v", err)
	}
	var d struct {
		Name         string   `json:"name"`
		Version      string   `json:"version"`
		Architecture string   `json:"architecture"`
		Description  string   `json:"description"`
		Repository   string   `json:"repository"`
		License      string   `json:"license,omitempty"`
		Group        string   `json:"group,omitempty"`
		URL          string   `json:"url,omitempty"`
		Size         uint64   `json:"size,omitempty"`
		Files        []string `json:"files,omitempty"`
	}
	if err := json.Unmarshal([]byte(raw), &d); err != nil {
		Fatal("error: %v", err)
	}

	fmt.Printf("  %-12s %s\n", "name:", d.Name)
	fmt.Printf("  %-12s %s\n", "version:", d.Version)
	if d.Architecture != "" {
		fmt.Printf("  %-12s %s\n", "arch:", d.Architecture)
	}
	if d.Repository != "" {
		fmt.Printf("  %-12s %s\n", "repo:", d.Repository)
	}
	if d.License != "" {
		fmt.Printf("  %-12s %s\n", "license:", d.License)
	}
	if d.Group != "" {
		fmt.Printf("  %-12s %s\n", "group:", d.Group)
	}
	if d.URL != "" {
		fmt.Printf("  %-12s %s\n", "url:", d.URL)
	}
	if d.Size > 0 {
		fmt.Printf("  %-12s %s\n", "size:", bytesHuman(int64(d.Size)))
	}
	if d.Description != "" {
		fmt.Printf("  %-12s %s\n", "summary:", d.Description)
	}
	if len(d.Files) > 0 {
		fmt.Printf("\n  files (%d):\n", len(d.Files))
		limit := len(d.Files)
		if limit > 30 {
			limit = 30
		}
		for _, f := range d.Files[:limit] {
			fmt.Printf("    %s\n", f)
		}
		if len(d.Files) > 30 {
			fmt.Printf("    ... (%d more)\n", len(d.Files)-30)
		}
	}
}

func handlePackageList(conn *dbus.Conn, obj dbus.BusObject, args []string) {
	var raw string
	err := obj.Call(Iface+".ListInstalledPackages", 0).Store(&raw)
	if err != nil {
		Fatal("error: %v", err)
	}
	type instPkg struct {
		Name    string `json:"name"`
		Arch    string `json:"arch,omitempty"`
		Version string `json:"version"`
		Pinned  bool   `json:"pinned,omitempty"`
	}
	var pkgs []instPkg
	if err := json.Unmarshal([]byte(raw), &pkgs); err != nil {
		Fatal("error: %v", err)
	}
	if len(pkgs) == 0 {
		fmt.Println("  no packages installed")
		return
	}
	for _, p := range pkgs {
		label := p.Name
		if p.Arch != "" {
			label += ":" + p.Arch
		}
		pinTag := ""
		if p.Pinned {
			pinTag = " [pinned]"
		}
		fmt.Printf("  %-34s %s%s\n", label, p.Version, pinTag)
	}
	fmt.Fprintf(os.Stderr, "\n  %d packages installed\n", len(pkgs))
}
