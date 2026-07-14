package extension

import "codeberg.org/flmp/sysmanager/libsyscore/transaction"

type ModuleMeta struct {
	ID       string
	Name     string
	Category string
	Tier     int // 1=self-managed, 2=wrapped, 3=entry
}

type Problem struct {
	ModuleID  string `json:"module_id"`
	Severity  string `json:"severity"` // error, warning, info
	Title     string `json:"title"`
	Detail    string `json:"detail,omitempty"`
	FixHint   string `json:"fix_hint,omitempty"`
}

type Module interface {
	Metadata() ModuleMeta
	NewBackend() (transaction.Backend, error)
	Diagnose() []Problem
}

var modules []Module

func Register(m Module) {
	for _, existing := range modules {
		if existing.Metadata().ID == m.Metadata().ID {
			return
		}
	}
	modules = append(modules, m)
}

func GetAll() []Module {
	return modules
}

func Find(id string) Module {
	for _, m := range modules {
		if m.Metadata().ID == id {
			return m
		}
	}
	return nil
}
