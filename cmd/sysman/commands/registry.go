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
				Name:        "set",
				Description: "Replace entire file content (alias for 'config file replace')",
				Handler:     handleConfigSet,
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
			{Name: "info", Description: "Show package information", Handler: handlePackageInfo},
			{Name: "list", Description: "List installed packages", Handler: handlePackageList},
		},
	},
	{
		Name:        "snapshot",
		Description: "Snapshot management (btrfs subvolume snapshots)",
		Subcommands: []Command{
			{Name: "create", Description: "Create a snapshot", Handler: handleSnapCreate},
			{Name: "list", Description: "List snapshots", Handler: handleSnapList},
			{Name: "info", Description: "Show snapshot details", Handler: handleSnapInfo},
			{Name: "rollback", Description: "Rollback to a snapshot", Handler: handleSnapRollback},
			{Name: "delete", Description: "Delete a snapshot", Handler: handleSnapDelete},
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
			{Name: "show", Description: "Show transaction details", Handler: txShow},
			{Name: "history", Description: "Show transaction history", Handler: txHistory},
		},
	},
	{
		Name:        "display",
		Description: "Open display settings",
		Handler:     handleDisplayOpen,
	},
	{
		Name:        "user",
		Description: "Open user accounts settings",
		Handler:     handleUserOpen,
	},
	{
		Name:        "boot",
		Description: "Open bootloader settings",
		Handler:     handleBootOpen,
	},
	{
		Name:        "rollback",
		Description: "Rollback a committed transaction",
		Handler:     handleTopRollback,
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
