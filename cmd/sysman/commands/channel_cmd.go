package commands

import (
	"encoding/json"
	"fmt"
	"os"
	"sort"

	"github.com/godbus/dbus/v5"
	"gopkg.in/yaml.v3"
)

// Channel is a named set of repositories (stable/testing/nightly).
type Channel struct {
	Description string `yaml:"description" json:"description"`
	Repos       []struct {
		Name     string `yaml:"name" json:"name"`
		URL      string `yaml:"url" json:"url"`
		Priority int    `yaml:"priority" json:"priority"`
	} `yaml:"repos" json:"repos"`
}

const channelFile = "/usr/share/sysmanager/channels.yaml"

var builtinChannels = map[string]Channel{
	"stable": {
		Description: "Stable releases (default)",
		Repos: []struct {
			Name     string `yaml:"name" json:"name"`
			URL      string `yaml:"url" json:"url"`
			Priority int    `yaml:"priority" json:"priority"`
		}{
			{Name: "stable", URL: "https://repo.flmp.org/stable", Priority: 10},
		},
	},
	"testing": {
		Description: "Testing — next release candidates",
		Repos: []struct {
			Name     string `yaml:"name" json:"name"`
			URL      string `yaml:"url" json:"url"`
			Priority int    `yaml:"priority" json:"priority"`
		}{
			{Name: "testing", URL: "https://repo.flmp.org/testing", Priority: 20},
		},
	},
	"nightly": {
		Description: "Nightly snapshots — expect breakage",
		Repos: []struct {
			Name     string `yaml:"name" json:"name"`
			URL      string `yaml:"url" json:"url"`
			Priority int    `yaml:"priority" json:"priority"`
		}{
			{Name: "nightly", URL: "https://repo.flmp.org/nightly", Priority: 30},
		},
	},
}

func loadChannels() map[string]Channel {
	channels := make(map[string]Channel, len(builtinChannels))
	for k, v := range builtinChannels {
		channels[k] = v
	}
	data, err := os.ReadFile(channelFile)
	if err != nil {
		return channels
	}
	var file struct {
		Channels map[string]Channel `yaml:"channels"`
	}
	if err := yaml.Unmarshal(data, &file); err != nil {
		return channels
	}
	for k, v := range file.Channels {
		channels[k] = v
	}
	return channels
}

func currentRepos(obj dbus.BusObject) []repoEntry {
	var raw string
	if err := dbusCall(obj, "RepoList").Store(&raw); err != nil {
		return nil
	}
	var repos []repoEntry
	json.Unmarshal([]byte(raw), &repos)
	return repos
}

func detectChannel(repos []repoEntry, channels map[string]Channel) string {
	have := make(map[string]bool)
	for _, r := range repos {
		have[r.URL] = true
	}
	best, bestHits := "", 0
	for name, ch := range channels {
		hits := 0
		for _, r := range ch.Repos {
			if have[r.URL] {
				hits++
			}
		}
		if hits > bestHits {
			best, bestHits = name, hits
		}
	}
	return best
}

func handleChannelList(conn *dbus.Conn, obj dbus.BusObject, args []string) {
	channels := loadChannels()
	repos := currentRepos(obj)
	current := detectChannel(repos, channels)

	names := make([]string, 0, len(channels))
	for n := range channels {
		names = append(names, n)
	}
	sort.Strings(names)

	fmt.Println("  Channels:")
	for _, n := range names {
		ch := channels[n]
		mark := "  "
		if n == current {
			mark = "* "
		}
		fmt.Printf("  %s%-10s %s\n", mark, n, ch.Description)
		for _, r := range ch.Repos {
			fmt.Printf("      %s (priority %d)\n", r.URL, r.Priority)
		}
	}
	if current == "" {
		fmt.Println("\n  (no channel matches the current repo configuration)")
	}
}

func handleChannelSwitch(conn *dbus.Conn, obj dbus.BusObject, args []string) {
	if len(args) < 1 {
		Fatal("usage: sysman channel switch <name>")
	}
	target := args[0]
	channels := loadChannels()
	ch, ok := channels[target]
	if !ok {
		Fatal("unknown channel %q (see 'sysman channel list')", target)
	}

	repos := currentRepos(obj)
	current := detectChannel(repos, channels)
	if current == target {
		fmt.Printf("  already on channel %s\n", target)
		return
	}

	// repos to remove: those belonging to other known channels
	targetURLs := make(map[string]bool)
	for _, r := range ch.Repos {
		targetURLs[r.URL] = true
	}
	channelURLs := make(map[string]string) // url -> channel name
	for n, c := range channels {
		if n == target {
			continue
		}
		for _, r := range c.Repos {
			channelURLs[r.URL] = n
		}
	}
	var toRemove []repoEntry
	for _, r := range repos {
		if _, isChannel := channelURLs[r.URL]; isChannel && !targetURLs[r.URL] {
			toRemove = append(toRemove, r)
		}
	}
	var toAdd []struct {
		Name     string `yaml:"name" json:"name"`
		URL      string `yaml:"url" json:"url"`
		Priority int    `yaml:"priority" json:"priority"`
	}
	have := make(map[string]bool)
	for _, r := range repos {
		have[r.URL] = true
	}
	for _, r := range ch.Repos {
		if !have[r.URL] {
			toAdd = append(toAdd, r)
		}
	}

	from := current
	if from == "" {
		from = "(none)"
	}
	fmt.Printf("  switch channel: %s → %s\n\n", from, target)
	for _, r := range toRemove {
		fmt.Printf("    - repo %s (%s)\n", r.Name, r.URL)
	}
	for _, r := range toAdd {
		fmt.Printf("    + repo %s (%s, priority %d)\n", r.Name, r.URL, r.Priority)
	}
	if len(toRemove) == 0 && len(toAdd) == 0 {
		fmt.Println("    nothing to change")
		return
	}
	fmt.Println("\n  note: repo switching is not yet a rollbackable transaction")
	if !Confirm("Continue?") {
		fmt.Println("cancelled")
		return
	}

	for _, r := range toRemove {
		if err := dbusCall(obj, "RepoRemove", r.Name).Store(); err != nil {
			Fatal("error removing repo %s: %v", r.Name, err)
		}
	}
	for _, r := range toAdd {
		if err := dbusCall(obj, "RepoAdd", r.Name, r.URL, int32(r.Priority)).Store(); err != nil {
			Fatal("error adding repo %s: %v", r.Name, err)
		}
	}
	if err := dbusCall(obj, "RepoSync").Store(); err != nil {
		Fatal("error syncing repos: %v", err)
	}
	fmt.Printf("  switched to %s\n", target)
}
