package extension

import "github.com/flmpst/sysmanager/libsyscore/transaction"

type ModuleMeta struct {
	ID       string
	Name     string
	Category string
	Tier     int // 1=self-managed, 2=wrapped, 3=entry
}

type Problem struct {
	ModuleID string `json:"module_id"`
	Severity string `json:"severity"` // error, warning, info
	Title    string `json:"title"`
	Detail   string `json:"detail,omitempty"`
	FixHint  string `json:"fix_hint,omitempty"`
}

type Module interface {
	Metadata() ModuleMeta
	NewBackend() (transaction.Backend, error)
	Diagnose() []Problem
}

// ExtensionProvider is the only bridge between the core and module sources.
// Built-in (compile-time init) modules are one provider; future providers
// (JSON-RPC over unix socket, DBus-discovered) implement the same interface.
type ExtensionProvider interface {
	List() []Module
}

// BuiltinProvider serves modules registered at compile time via init().
type BuiltinProvider struct{}

func (BuiltinProvider) List() []Module { return builtinModules }

var (
	builtinModules []Module
	providers      []ExtensionProvider
)

func init() {
	RegisterProvider(BuiltinProvider{})
}

// Register adds a compile-time module to the builtin provider.
func Register(m Module) {
	for _, existing := range builtinModules {
		if existing.Metadata().ID == m.Metadata().ID {
			return
		}
	}
	builtinModules = append(builtinModules, m)
}

// RegisterProvider adds a module source (e.g. a future RPC provider).
func RegisterProvider(p ExtensionProvider) {
	providers = append(providers, p)
}

// Providers returns all registered module sources.
func Providers() []ExtensionProvider {
	return providers
}

// GetAll aggregates modules from every registered provider.
func GetAll() []Module {
	var out []Module
	seen := make(map[string]bool)
	for _, p := range providers {
		for _, m := range p.List() {
			id := m.Metadata().ID
			if seen[id] {
				continue
			}
			seen[id] = true
			out = append(out, m)
		}
	}
	return out
}

func Find(id string) Module {
	for _, m := range GetAll() {
		if m.Metadata().ID == id {
			return m
		}
	}
	return nil
}
