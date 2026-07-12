package commands

import "github.com/godbus/dbus/v5"

type Command struct {
	Name        string
	Description string
	Handler     func(conn *dbus.Conn, obj dbus.BusObject, args []string)
	Subcommands []Command
	Hidden      bool
}

var tree = []Command{
	{
		Name:        "install",
		Description: "Install a package",
		Handler:     runSimple("install"),
	},
	{
		Name:        "remove",
		Description: "Remove a package",
		Handler:     runSimple("remove"),
	},
	{
		Name:        "enable",
		Description: "Enable a system service",
		Handler:     runSimple("enable"),
	},
	{
		Name:        "disable",
		Description: "Disable a system service",
		Handler:     runSimple("disable"),
	},
	{
		Name:        "config",
		Description: "Configuration management",
		Subcommands: []Command{
			{
				Name:        "get",
				Description: "Show a config file content",
				Handler:     handleConfigGet,
			},
			{
				Name:        "file",
				Description: "Low-level file operations",
				Subcommands: []Command{
					{
						Name:        "replace",
						Description: "Replace entire file content (atomic write)",
						Handler:     handleFileReplace,
					},
					{
						Name:        "append",
						Description: "Append content to a file",
						Handler:     handleFileAppend,
					},
					{
						Name:        "remove-line",
						Description: "Remove lines matching content from a file",
						Handler:     handleFileRemoveLine,
					},
				},
			},
		},
	},
	{
		Name:        "package",
		Description: "Package management utilities",
		Subcommands: []Command{
			{Name: "search", Description: "Search packages in repositories", Handler: handlePackageSearch},
			{Name: "info", Description: "Show package information (coming soon)", Handler: stubHandler("package info")},
			{Name: "list", Description: "List installed packages (coming soon)", Handler: stubHandler("package list")},
		},
	},
	{
		Name:        "snapshot",
		Description: "Snapshot management (stub — library exists, not wired to DBus)",
		Subcommands: []Command{
			{Name: "create", Description: "Create a snapshot", Handler: stubHandler("snapshot create")},
			{Name: "list", Description: "List snapshots", Handler: stubHandler("snapshot list")},
			{Name: "restore", Description: "Restore a snapshot", Handler: stubHandler("snapshot restore")},
		},
	},
	{
		Name:        "transaction",
		Description: "Low-level transaction operations",
		Subcommands: []Command{
			{Name: "begin", Description: "Start a new transaction", Handler: txBegin},
			{Name: "add", Description: "Add an action to a transaction", Handler: txAdd},
			{Name: "preview", Description: "Preview transaction changes", Handler: txPreview},
			{Name: "commit", Description: "Commit a pending transaction", Handler: txCommit},
			{Name: "rollback", Description: "Rollback a committed transaction", Handler: txRollback},
			{Name: "history", Description: "Show transaction history", Handler: txHistory},
		},
	},
	{
		Name:        "history",
		Description: "Show transaction history",
		Handler:     txHistory,
	},
}

func All() []Command {
	return tree
}
