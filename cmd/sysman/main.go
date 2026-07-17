package main

import (
	"fmt"
	"os"
	"strings"

	"codeberg.org/flmp/sysmanager/cmd/sysman/commands"
	"github.com/godbus/dbus/v5"
)

func main() {
	conn, err := dbus.ConnectSessionBus()
	if err != nil {
		fmt.Fprintf(os.Stderr, "dbus: %v\n", err)
		os.Exit(1)
	}
	var hasOwner bool
	if busErr := conn.BusObject().Call("org.freedesktop.DBus.NameHasOwner", 0, commands.BusName).Store(&hasOwner); busErr != nil || !hasOwner {
		conn.Close()
		conn, err = dbus.ConnectSystemBus()
		if err != nil {
			fmt.Fprintf(os.Stderr, "dbus: %v\n", err)
			os.Exit(1)
		}
	}
	defer conn.Close()

	obj := conn.Object(commands.BusName, commands.ObjectPath)

	args := os.Args[1:]
	if len(args) < 1 || args[0] == "--help" || args[0] == "-h" {
		commands.HelpHandler(conn, obj, nil)
		return
	}

	args = commands.StripGlobalFlags(args)
	if len(args) < 1 {
		commands.HelpHandler(conn, obj, nil)
		return
	}

	if args[0] == "help" {
		commands.HelpHandler(conn, obj, args[1:])
		return
	}

	for _, c := range commands.All() {
		if c.Name == args[0] {
			dispatchCommand(c, conn, obj, args[1:], nil)
			return
		}
	}

	fmt.Fprintf(os.Stderr, "unknown command: %s\n", args[0])
	printHints(args[0])
	fmt.Fprintln(os.Stderr)
	commands.HelpHandler(conn, obj, nil)
}

func dispatchCommand(cmd commands.Command, conn *dbus.Conn, obj dbus.BusObject, args []string, parentPath []string) {
	if len(args) > 0 && (args[0] == "--help" || args[0] == "-h") {
		commands.PrintCmdHelp(cmd, append(parentPath, cmd.Name))
		return
	}

	if len(cmd.Subcommands) > 0 {
		if len(args) < 1 {
			commands.PrintCmdHelp(cmd, append(parentPath, cmd.Name))
			return
		}
		sub := args[0]
		for _, s := range cmd.Subcommands {
			if s.Name == sub {
				if s.Handler != nil {
					s.Handler(conn, obj, args[1:])
				} else {
					dispatchCommand(s, conn, obj, args[1:], append(parentPath, cmd.Name))
				}
				return
			}
		}
		fmt.Fprintf(os.Stderr, "unknown %s command: %s\n\n", cmd.Name, sub)
		commands.PrintCmdHelp(cmd, append(parentPath, cmd.Name))
		return
	}

	if cmd.Handler != nil {
		cmd.Handler(conn, obj, args)
	}
}

func printHints(bad string) {
	best := ""
	for _, c := range commands.All() {
		if c.Hidden {
			continue
		}
		if strings.HasPrefix(c.Name, bad) {
			best = c.Name
			break
		}
		lev := levenshtein(bad, c.Name)
		if lev < 3 {
			best = c.Name
		}
	}
	if best != "" {
		fmt.Fprintf(os.Stderr, "\ndid you mean '%s'?\n", best)
	}
}

func levenshtein(a, b string) int {
	la, lb := len(a), len(b)
	d := make([][]int, la+1)
	for i := range d {
		d[i] = make([]int, lb+1)
		d[i][0] = i
	}
	for j := range d[0] {
		d[0][j] = j
	}
	for j := 1; j <= lb; j++ {
		for i := 1; i <= la; i++ {
			cost := 1
			if a[i-1] == b[j-1] {
				cost = 0
			}
			d[i][j] = min(d[i-1][j]+1, min(d[i][j-1]+1, d[i-1][j-1]+cost))
		}
	}
	return d[la][lb]
}
