package fmpm

import (
	"codeberg.org/flmp/sysmanager/libsyscore/extension"
	"codeberg.org/flmp/sysmanager/libsyscore/transaction"
)

func init() {
	extension.Register(fmpmModule{})
}

type fmpmModule struct{}

func (fmpmModule) Metadata() extension.ModuleMeta {
	return extension.ModuleMeta{
		ID:       "fmpm_legacy",
		Name:     "Package Management (legacy fmpm)",
		Category: "System",
		Tier:     1,
	}
}

func (fmpmModule) NewBackend() (transaction.Backend, error) {
	return New("/var/lib/fmpm", "/var/cache/fmpm"), nil
}

func (fmpmModule) Diagnose() []extension.Problem {
	return nil
}
