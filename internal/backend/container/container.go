// Package container lists containers via podman (preferred) or docker.
// Tier 2 read-only wrapper — no transaction support.
package container

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
)

type Container struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Image   string `json:"image"`
	Status  string `json:"status"`
	State   string `json:"state"`
	Runtime string `json:"runtime"` // podman | docker
}

type Client struct {
	simulate bool
}

func New() *Client {
	return &Client{simulate: os.Getenv("SYSMGR_SIMULATE_CONTAINER") == "1"}
}

// podman ps --format json emits an array with these fields
// (docker emits the same shape for `docker ps --format json` per line).
type psEntry struct {
	ID      string `json:"Id"`
	Names   string `json:"Names"`
	Image   string `json:"Image"`
	Status  string `json:"Status"`
	State   string `json:"State"`
}

func (c *Client) List() ([]Container, error) {
	if c.simulate {
		return []Container{
			{ID: "a1b2c3d4e5f6", Name: "devbox", Image: "localhost/dev:latest", Status: "Up 2 hours", State: "running", Runtime: "podman"},
		}, nil
	}
	if path, err := exec.LookPath("podman"); err == nil {
		return listWith(path, "podman")
	}
	if path, err := exec.LookPath("docker"); err == nil {
		return listWith(path, "docker")
	}
	return nil, fmt.Errorf("container: neither podman nor docker found")
}

func listWith(bin, runtime string) ([]Container, error) {
	out, err := exec.Command(bin, "ps", "-a", "--format", "json").Output()
	if err != nil {
		return nil, fmt.Errorf("container: %s ps: %w", runtime, err)
	}
	var result []Container
	// podman emits a JSON array; docker emits one JSON object per line
	var arr []psEntry
	if err := json.Unmarshal(out, &arr); err != nil {
		for _, line := range splitLines(string(out)) {
			if line == "" {
				continue
			}
			var e psEntry
			if err := json.Unmarshal([]byte(line), &e); err == nil {
				arr = append(arr, e)
			}
		}
	}
	for _, e := range arr {
		id := e.ID
		if len(id) > 12 {
			id = id[:12]
		}
		result = append(result, Container{
			ID: id, Name: e.Names, Image: e.Image,
			Status: e.Status, State: e.State, Runtime: runtime,
		})
	}
	if result == nil {
		result = []Container{}
	}
	return result, nil
}

func splitLines(s string) []string {
	var lines []string
	start := 0
	for i := 0; i < len(s); i++ {
		if s[i] == '\n' {
			lines = append(lines, s[start:i])
			start = i + 1
		}
	}
	if start < len(s) {
		lines = append(lines, s[start:])
	}
	return lines
}
