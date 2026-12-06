package commands

import (
	"fmt"
	"os"
	"os/exec"
	"time"

	"github.com/godbus/dbus/v5"
)

// withSpinner runs fn while displaying a lightweight terminal spinner on stderr
// so long D-Bus operations (repo sync, update checks) never look frozen.
func withSpinner(label string, fn func() error) error {
	done := make(chan struct{})
	go func() {
		frames := []rune{'⠋', '⠙', '⠹', '⠸', '⠼', '⠴', '⠦', '⠧', '⠇', '⠏'}
		i := 0
		ticker := time.NewTicker(100 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-done:
				fmt.Fprintf(os.Stderr, "\r\033[K")
				return
			case <-ticker.C:
				fmt.Fprintf(os.Stderr, "\r  %c %s", frames[i%len(frames)], label)
				i++
			}
		}
	}()
	err := fn()
	close(done)
	time.Sleep(15 * time.Millisecond)
	return err
}

func runFMPMMirror(sub string, args []string) {
	full := append([]string{"mirror", sub}, args...)
	cmd := exec.Command("fmpm", full...)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	cmd.Stdin = os.Stdin
	if err := cmd.Run(); err != nil {
		Fatal("mirror %s failed: %v", sub, err)
	}
}

func handleMirrorList(_ *dbus.Conn, _ dbus.BusObject, args []string) {
	runFMPMMirror("list", args)
}

func handleMirrorSet(_ *dbus.Conn, _ dbus.BusObject, args []string) {
	if len(args) < 1 {
		Fatal("usage: sysman mirror set <name>")
	}
	runFMPMMirror("set", args)
}

func handleMirrorAdd(_ *dbus.Conn, _ dbus.BusObject, args []string) {
	if len(args) < 1 {
		Fatal("usage: sysman mirror add <base-url> [name]")
	}
	runFMPMMirror("add", args)
}

func handleMirrorAuto(_ *dbus.Conn, _ dbus.BusObject, args []string) {
	runFMPMMirror("auto", args)
}
