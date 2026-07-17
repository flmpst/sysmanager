package commands

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/godbus/dbus/v5"
	"gopkg.in/yaml.v3"
)

// Profile is a named bundle of packages that can be enabled in a single
// transaction (TODOS: software collections / Developer Mode).
type Profile struct {
	Name        string            `yaml:"name" json:"name"`
	Description string            `yaml:"description" json:"description"`
	Packages    []string          `yaml:"packages" json:"packages"`
	Optional    map[string]string `yaml:"optional" json:"optional,omitempty"`
}

var builtinProfiles = []Profile{
	{
		Name:        "developer",
		Description: "Compilers, build tools, debuggers, version control",
		Packages:    []string{"gcc", "clang", "make", "cmake", "gdb", "git", "python3", "go", "rust"},
		Optional: map[string]string{
			"docker":  "Container runtime",
			"podman":  "Daemonless containers",
			"strace":  "System call tracer",
			"valgrind": "Memory debugger",
		},
	},
	{
		Name:        "gaming",
		Description: "Game platforms and performance tooling",
		Packages:    []string{"steam", "gamemode", "mangohud"},
		Optional: map[string]string{
			"wine":     "Windows compatibility layer",
			"lutris":   "Game manager",
			"corectrl": "GPU performance tuning",
		},
	},
}

const profileDir = "/usr/share/sysmanager/profiles"

func loadProfiles() []Profile {
	profiles := append([]Profile(nil), builtinProfiles...)
	seen := make(map[string]bool)
	for _, p := range profiles {
		seen[p.Name] = true
	}
	entries, err := os.ReadDir(profileDir)
	if err != nil {
		return profiles
	}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".yaml") {
			continue
		}
		data, err := os.ReadFile(filepath.Join(profileDir, e.Name()))
		if err != nil {
			continue
		}
		var p Profile
		if err := yaml.Unmarshal(data, &p); err != nil || p.Name == "" {
			continue
		}
		if seen[p.Name] {
			for i := range profiles {
				if profiles[i].Name == p.Name {
					profiles[i] = p
				}
			}
		} else {
			profiles = append(profiles, p)
			seen[p.Name] = true
		}
	}
	return profiles
}

func findProfile(name string) *Profile {
	for _, p := range loadProfiles() {
		if p.Name == name {
			return &p
		}
	}
	return nil
}

func handleProfileList(conn *dbus.Conn, obj dbus.BusObject, args []string) {
	profiles := loadProfiles()
	fmt.Println("  Available profiles:")
	for _, p := range profiles {
		fmt.Printf("    %-14s %s (%d packages", p.Name, p.Description, len(p.Packages))
		if len(p.Optional) > 0 {
			fmt.Printf(", %d optional", len(p.Optional))
		}
		fmt.Println(")")
	}
}

func handleProfileShow(conn *dbus.Conn, obj dbus.BusObject, args []string) {
	if len(args) < 1 {
		Fatal("usage: sysman profile show <name>")
	}
	p := findProfile(args[0])
	if p == nil {
		Fatal("profile %q not found", args[0])
	}
	fmt.Printf("  %s — %s\n\n", p.Name, p.Description)
	fmt.Println("  packages:")
	for _, pkg := range p.Packages {
		fmt.Printf("    • %s\n", pkg)
	}
	if len(p.Optional) > 0 {
		fmt.Println("  optional (--with name[,name...]):")
		keys := make([]string, 0, len(p.Optional))
		for k := range p.Optional {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			fmt.Printf("    ○ %-12s %s\n", k, p.Optional[k])
		}
	}
}

func handleProfileEnable(conn *dbus.Conn, obj dbus.BusObject, args []string) {
	if len(args) < 1 {
		Fatal("usage: sysman profile enable <name> [--with opt1,opt2]")
	}
	name := args[0]
	p := findProfile(name)
	if p == nil {
		Fatal("profile %q not found", name)
	}

	var with []string
	for i, a := range args {
		if a == "--with" && i+1 < len(args) {
			with = strings.Split(args[i+1], ",")
		}
		if strings.HasPrefix(a, "--with=") {
			with = strings.Split(strings.TrimPrefix(a, "--with="), ",")
		}
	}

	names := append([]string(nil), p.Packages...)
	for _, opt := range with {
		opt = strings.TrimSpace(opt)
		if opt == "" {
			continue
		}
		if _, ok := p.Optional[opt]; !ok {
			Fatal("profile %q has no optional component %q", name, opt)
		}
		names = append(names, opt)
	}

	names = suggestNames(obj, names)

	var actions []actionDef
	for _, n := range names {
		actions = append(actions, actionDef{Type: "install", Target: n, Params: "{}"})
	}
	if TxReason == "" {
		TxReason = "enable profile " + name
	}
	RunMultiTx(obj, actions, fmt.Sprintf("Will enable profile %s: %s", name, strings.Join(names, ", ")))
}
