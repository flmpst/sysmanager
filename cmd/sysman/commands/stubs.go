package commands

func init() {
	tree = append(tree,
		Command{
			Name:        "repo",
			Description: "Repository management",
			Subcommands: []Command{
				{Name: "list", Description: "List repositories", Handler: handleRepoList},
				{Name: "add", Description: "Add a repository", Handler: handleRepoAdd},
				{Name: "remove", Description: "Remove a repository", Handler: handleRepoRemove},
				{Name: "refresh", Description: "Refresh all repositories", Handler: handleRepoRefresh},
			},
		},
		Command{
			Name:        "profile",
			Description: "Software profiles (feature bundles)",
			Subcommands: []Command{
				{Name: "list", Description: "List available profiles", Handler: handleProfileList},
				{Name: "show", Description: "Show profile contents", Handler: handleProfileShow},
				{Name: "enable", Description: "Enable a profile (installs its packages in one transaction)", Handler: handleProfileEnable},
			},
		},
		Command{
			Name:        "channel",
			Description: "Repository channels (stable/testing/nightly)",
			Subcommands: []Command{
				{Name: "list", Description: "List channels and current selection", Handler: handleChannelList},
				{Name: "switch", Description: "Switch to a channel", Handler: handleChannelSwitch},
			},
		},
		Command{
			Name:        "migrate",
			Description: "Export/import system profile for new machines",
			Subcommands: []Command{
				{Name: "export", Description: "Export installed packages (and configs) to a file", Handler: handleMigrateExport},
				{Name: "import", Description: "Install packages and restore configs from a file", Handler: handleMigrateImport},
			},
		},
		Command{
			Name:        "network",
			Description: "Network status and WiFi control (NetworkManager)",
			Subcommands: []Command{
				{Name: "list", Description: "List network devices and states", Handler: handleNetworkList},
				{Name: "wifi", Description: "Toggle WiFi power (on/off)", Handler: handleNetworkWifi},
				{Name: "scan", Description: "Request a WiFi scan", Handler: handleNetworkScan},
			},
		},
		Command{
			Name:        "container",
			Description: "Container integration (podman/docker)",
			Subcommands: []Command{
				{Name: "list", Description: "List containers", Handler: handleContainerList},
			},
		},
		Command{
			Name:        "system",
			Description: "System diagnostics",
			Subcommands: []Command{
				{Name: "status", Description: "System hardware overview", Handler: handleSystemStatus},
				{Name: "overview", Description: "System overview dashboard", Handler: handleSystemOverview},
				{Name: "doctor", Description: "Run system diagnostics", Handler: handleSystemDoctor},
				{Name: "repair", Description: "Attempt system repair", Handler: handleSystemRepair},
				{Name: "report", Description: "Create diagnostic bundle (zip) for bug reports", Handler: handleSystemReport},
				{Name: "boot-time", Description: "Show boot time analysis", Handler: handleSystemBootTime},
				{Name: "digest", Description: "Weekly activity summary (transactions, packages, snapshots)", Handler: handleSystemDigest},
			},
		},
		Command{
			Name:        "service",
			Description: "Service management",
			Subcommands: []Command{
				{Name: "create", Description: "Create a systemd service unit", Handler: handleServiceCreate},
				{Name: "enable", Description: "Enable a service", Handler: runSimple("enable")},
				{Name: "disable", Description: "Disable a service", Handler: runSimple("disable")},
				{Name: "start", Description: "Start a service", Handler: runSimple("start")},
				{Name: "stop", Description: "Stop a service", Handler: runSimple("stop")},
				{Name: "mask", Description: "Mask a service", Handler: runSimple("mask")},
				{Name: "unmask", Description: "Unmask a service", Handler: runSimple("unmask")},
				{Name: "status", Description: "Show a single service status", Handler: handleServiceStatus},
				{Name: "list", Description: "List services", Handler: handleServiceList},
			},
		},
	)
}
