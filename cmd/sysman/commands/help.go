package commands

import (
	"fmt"
	"os"
	"strings"

	"github.com/godbus/dbus/v5"
)

var HelpHandler func(conn *dbus.Conn, obj dbus.BusObject, args []string)

func init() {
	HelpHandler = handleHelp
}

func handleHelp(conn *dbus.Conn, obj dbus.BusObject, args []string) {
	if len(args) > 0 {
		findAndShowHelp(args)
		return
	}
	PrintTopUsage()
	os.Exit(0)
}

func PrintTopUsage() {
	fmt.Fprintf(os.Stderr, "Usage: sysman <command> [args]\n\nCommands:\n")
	for _, c := range tree {
		if c.Hidden {
			continue
		}
		fmt.Fprintf(os.Stderr, "  %-12s %s\n", c.Name, c.Description)
	}
	fmt.Fprintf(os.Stderr, "\nSee 'sysman help <command>' for details.\n")
}

func findAndShowHelp(path []string) {
	var found *Command
	remaining := tree
	for i, name := range path {
		match := false
		for j, c := range remaining {
			if c.Name == name {
				found = &remaining[j]
				remaining = c.Subcommands
				match = true
				if i == len(path)-1 {
					PrintCmdHelp(*found, path)
					return
				}
				break
			}
		}
		if !match {
			fmt.Fprintf(os.Stderr, "unknown command: %s\n", name)
			os.Exit(1)
		}
	}
	fmt.Fprintf(os.Stderr, "unknown command\n")
	os.Exit(1)
}

func PrintCmdHelp(cmd Command, fullPath []string) {
	full := strings.Join(fullPath, " ")

	if len(cmd.Subcommands) > 0 {
		if cmd.Description != "" {
			fmt.Fprintf(os.Stderr, "%s — %s\n\n", full, cmd.Description)
		}
		fmt.Fprintf(os.Stderr, "Usage: sysman %s <command> [args]\n\nCommands:\n", full)
		printSubTree(cmd.Subcommands, "  ")
	} else {
		if cmd.Description != "" {
			fmt.Fprintf(os.Stderr, "%s — %s\n", full, cmd.Description)
		} else {
			fmt.Fprintf(os.Stderr, "%s\n", full)
		}
	}
	os.Exit(0)
}

func printSubTree(cmds []Command, indent string) {
	for _, sub := range cmds {
		if sub.Hidden {
			continue
		}
		if len(sub.Subcommands) > 0 {
			fmt.Fprintf(os.Stderr, "%s%-12s %s\n", indent, sub.Name, sub.Description)
			printSubTree(sub.Subcommands, indent+"  ")
		} else {
			fmt.Fprintf(os.Stderr, "%s%-12s %s\n", indent, sub.Name, sub.Description)
		}
	}
}
