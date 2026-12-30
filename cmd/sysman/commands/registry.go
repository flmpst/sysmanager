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
		Name:        "tui",
		Description: "Launch YaST2-style interactive system control center",
		Handler:     handleTUI,
	},
	{
		Name:        "install",
		Description: "Install a package",
		Handler:     runSimple("install"),
	},
	{
		Name:        "remove",
		Description: "Remove a package (--purge also deletes its config files)",
		Handler:     runRemove,
	},
	{
		Name:        "update",
		Description: "Apply pending updates, categorized (security/kernel/normal)",
		Handler:     handleUpdate,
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
				Description: "Set configuration values (hostname, timezone, etc.)",
				Subcommands: []Command{
					{
						Name:        "hostname",
						Description: "Set system hostname",
						Handler:     handleSemanticSet("set_hostname"),
					},
					{
						Name:        "timezone",
						Description: "Set system timezone",
						Handler:     handleSemanticSet("set_timezone"),
					},
					{
						Name:        "locale",
						Description: "Set system locale",
						Handler:     handleSemanticSet("set_locale"),
					},
					{
						Name:        "keymap",
						Description: "Set keyboard layout",
						Handler:     handleSemanticSet("set_keymap"),
					},
					{
						Name:        "ntp",
						Description: "Enable/disable NTP (true/false)",
						Handler:     handleSemanticSet("set_ntp"),
					},
					{
						Name:        "file",
						Description: "Replace entire file content (low-level)",
						Handler:     handleConfigSet,
					},
				},
			},
			{
				Name:        "add",
				Description: "Add configuration entries",
				Subcommands: []Command{
					{
						Name:        "dns",
						Description: "Add a DNS server to resolv.conf",
						Handler:     handleDNSAdd,
					},
					{
						Name:        "hosts",
						Description: "Add a hosts entry",
						Handler:     handleHostsAdd,
					},
				},
			},
			{
				Name:        "remove",
				Description: "Remove configuration entries",
				Subcommands: []Command{
					{
						Name:        "dns",
						Description: "Remove a DNS server from resolv.conf",
						Handler:     handleDNSRemove,
					},
					{
						Name:        "hosts",
						Description: "Remove hosts entries by IP",
						Handler:     handleHostsRemove,
					},
				},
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
		Name:        "mirror",
		Description: "Manage FMPM mirror groups (list/set/add/auto benchmark)",
		Subcommands: []Command{
			{Name: "list", Description: "List known mirrors in the official group", Handler: handleMirrorList},
			{Name: "set", Description: "Switch primary mirror by short name (e.g. tuna)", Handler: handleMirrorSet},
			{Name: "add", Description: "Add a custom mirror base URL", Handler: handleMirrorAdd},
			{Name: "auto", Description: "Benchmark mirrors concurrently and rank fastest first", Handler: handleMirrorAuto},
		},
	},
	{
		Name:        "package",
		Description: "Package management utilities",
		Subcommands: []Command{
			{Name: "search", Description: "Search packages in repositories", Handler: handlePackageSearch},
			{Name: "info", Description: "Show package information", Handler: handlePackageInfo},
			{Name: "show", Description: "Show full package details (license, size, files)", Handler: handlePackageShow},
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
			{Name: "diff", Description: "Show file-level state diff of a transaction", Handler: txDiff},
			{Name: "history", Description: "Show transaction history", Handler: txHistory},
			{Name: "purge", Description: "Delete history older than N days (keeps failed)", Handler: txPurge},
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
		Description: "Bootloader and boot entries (systemd-boot)",
		Subcommands: []Command{
			{Name: "list", Description: "List boot entries", Handler: handleBootList},
			{Name: "default", Description: "Set the default boot entry", Handler: handleBootSetDefault(false)},
			{Name: "once", Description: "Boot an entry only on the next boot", Handler: handleBootSetDefault(true)},
			{Name: "settings", Description: "Open bootloader settings (DE native)", Handler: handleBootOpen},
		},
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
