package commands

func init() {
	tree = append(tree,
		Command{
			Name:        "repo",
			Description: "Repository management (coming soon)",
			Subcommands: []Command{
				{Name: "list", Description: "List repositories", Handler: stubHandler("repo list")},
				{Name: "add", Description: "Add a repository", Handler: stubHandler("repo add")},
				{Name: "remove", Description: "Remove a repository", Handler: stubHandler("repo remove")},
				{Name: "refresh", Description: "Refresh all repositories", Handler: stubHandler("repo refresh")},
			},
		},
		Command{
			Name:        "system",
			Description: "System diagnostics",
			Subcommands: []Command{
				{Name: "status", Description: "System hardware overview", Handler: handleSystemStatus},
				{Name: "doctor", Description: "Run system diagnostics (coming soon)", Handler: stubHandler("system doctor")},
				{Name: "repair", Description: "Attempt system repair (coming soon)", Handler: stubHandler("system repair")},
			},
		},
		Command{
			Name:        "service",
			Description: "Service management",
			Subcommands: []Command{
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
