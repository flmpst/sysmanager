package config

import (
	"codeberg.org/flmp/sysmanager/libsyscore/extension"
	"codeberg.org/flmp/sysmanager/libsyscore/transaction"
)

func init() {
	extension.Register(configModule{})
}

type configModule struct{}

func (configModule) Metadata() extension.ModuleMeta {
	return extension.ModuleMeta{
		ID:       "config",
		Name:     "Configuration Files",
		Category: "System",
		Tier:     1,
	}
}

func (configModule) NewBackend() (transaction.Backend, error) {
	return New(), nil
}

func (configModule) Diagnose() []extension.Problem {
	return nil
}
