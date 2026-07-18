// Package boot wraps systemd-boot (bootctl) as a Tier 2 module.
// Read/write via loader entries on the ESP; no transaction support.
package boot

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
)

type Entry struct {
	ID      string `json:"id"`      // file name, e.g. flmp-6.9.3.conf
	Title   string `json:"title"`   // title line
	Linux   string `json:"linux"`   // kernel path
	Default bool   `json:"default"` // current default
}

type Client struct {
	entriesDir string
}

func New() *Client {
	for _, dir := range []string{"/boot/loader/entries", "/efi/loader/entries", "/boot/efi/loader/entries"} {
		if st, err := os.Stat(dir); err == nil && st.IsDir() {
			return &Client{entriesDir: dir}
		}
	}
	return &Client{}
}

func (c *Client) Available() bool { return c.entriesDir != "" }

func (c *Client) loaderConf() string {
	return filepath.Join(filepath.Dir(c.entriesDir), "loader.conf")
}

func (c *Client) defaultID() string {
	data, err := os.ReadFile(c.loaderConf())
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(string(data), "\n") {
		f := strings.Fields(line)
		if len(f) == 2 && f[0] == "default" {
			return f[1]
		}
	}
	return ""
}

func (c *Client) List() ([]Entry, error) {
	if !c.Available() {
		return nil, fmt.Errorf("boot: systemd-boot entries not found")
	}
	files, err := filepath.Glob(filepath.Join(c.entriesDir, "*.conf"))
	if err != nil {
		return nil, err
	}
	sort.Strings(files)
	def := c.defaultID()
	var entries []Entry
	for _, f := range files {
		e := Entry{ID: filepath.Base(f)}
		if e.ID == def {
			e.Default = true
		}
		data, err := os.ReadFile(f)
		if err != nil {
			continue
		}
		for _, line := range strings.Split(string(data), "\n") {
			f := strings.Fields(line)
			if len(f) < 2 {
				continue
			}
			switch f[0] {
			case "title":
				e.Title = strings.Join(f[1:], " ")
			case "linux":
				e.Linux = f[len(f)-1]
			}
		}
		if e.Title == "" {
			e.Title = e.ID
		}
		entries = append(entries, e)
	}
	if entries == nil {
		entries = []Entry{}
	}
	return entries, nil
}

// SetDefault makes id the boot default; when once is true the entry boots
// only on the next boot (one-shot).
func (c *Client) SetDefault(id string, once bool) error {
	if !c.Available() {
		return fmt.Errorf("boot: systemd-boot entries not found")
	}
	// validate the entry exists
	if _, err := os.Stat(filepath.Join(c.entriesDir, id)); err != nil {
		return fmt.Errorf("boot: entry %s not found", id)
	}
	if _, err := exec.LookPath("bootctl"); err == nil {
		args := []string{"set-default", id}
		if once {
			args = []string{"set-oneshot", id}
		}
		if out, err := exec.Command("bootctl", args...).CombinedOutput(); err != nil {
			return fmt.Errorf("bootctl %s: %s: %w", strings.Join(args, " "), strings.TrimSpace(string(out)), err)
		}
		return nil
	}
	if once {
		return fmt.Errorf("boot: one-shot boot requires bootctl")
	}
	// fallback: edit loader.conf directly
	conf := c.loaderConf()
	data, err := os.ReadFile(conf)
	if err != nil {
		return fmt.Errorf("boot: read loader.conf: %w", err)
	}
	var out []string
	found := false
	for _, line := range strings.Split(string(data), "\n") {
		if strings.HasPrefix(line, "default") {
			out = append(out, "default "+id)
			found = true
		} else {
			out = append(out, line)
		}
	}
	if !found {
		out = append(out, "default "+id)
	}
	content := strings.Join(out, "\n")
	if !strings.HasSuffix(content, "\n") {
		content += "\n"
	}
	return os.WriteFile(conf, []byte(content), 0644)
}
