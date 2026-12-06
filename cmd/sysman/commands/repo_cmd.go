package commands

import (
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/godbus/dbus/v5"
)

type repoEntry struct {
	Name     string `json:"name"`
	URL      string `json:"url"`
	Priority int    `json:"priority"`
}

func handleRepoList(conn *dbus.Conn, obj dbus.BusObject, args []string) {
	var raw string
	err := obj.Call(Iface+".RepoList", 0).Store(&raw)
	if err != nil {
		Fatal("error: %v", err)
	}
	var repos []repoEntry
	if err := json.Unmarshal([]byte(raw), &repos); err != nil {
		Fatal("error: %v", err)
	}
	if len(repos) == 0 {
		fmt.Println("  no repositories configured")
		return
	}
	for _, r := range repos {
		fmt.Printf("  %-20s %-50s priority=%d\n", r.Name, r.URL, r.Priority)
	}
	fmt.Fprintf(os.Stderr, "\n  %d repositories\n", len(repos))
}

func handleRepoAdd(conn *dbus.Conn, obj dbus.BusObject, args []string) {
	if len(args) < 2 {
		Fatal("usage: sysman repo add <name> <url> [priority]")
	}
	name := args[0]
	url := args[1]
	priority := 50
	if len(args) >= 3 {
		var err error
		priority, err = strconv.Atoi(args[2])
		if err != nil {
			Fatal("invalid priority: %s", args[2])
		}
	}
	err := obj.Call(Iface+".RepoAdd", 0, name, url, int32(priority)).Store()
	if err != nil {
		Fatal("error: %v", err)
	}
	fmt.Println("  repository added")
}

func handleRepoRemove(conn *dbus.Conn, obj dbus.BusObject, args []string) {
	if len(args) < 1 {
		Fatal("usage: sysman repo remove <name>")
	}
	name := strings.Join(args, " ")
	err := obj.Call(Iface+".RepoRemove", 0, name).Store()
	if err != nil {
		Fatal("error: %v", err)
	}
	fmt.Println("  repository removed")
}

func handleRepoRefresh(conn *dbus.Conn, obj dbus.BusObject, args []string) {
	err := withSpinner("Refreshing repositories...", func() error {
		return obj.Call(Iface+".RepoSync", 0).Store()
	})
	if err != nil {
		Fatal("error: %v", err)
	}
	fmt.Println("  repositories refreshed")
}
