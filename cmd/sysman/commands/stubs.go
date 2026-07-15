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
			Name:        "system",
			Description: "System diagnostics",
			Subcommands: []Command{
				{Name: "status", Description: "System hardware overview", Handler: handleSystemStatus},
				{Name: "overview", Description: "System overview dashboard", Handler: handleSystemOverview},
				{Name: "doctor", Description: "Run system diagnostics", Handler: handleSystemDoctor},
				{Name: "repair", Description: "Attempt system repair", Handler: handleSystemRepair},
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
