package service

import (
	"codeberg.org/flmp/sysmanager/libsyscore/extension"
	"codeberg.org/flmp/sysmanager/libsyscore/transaction"
)

func init() {
	extension.Register(svcModule{})
}

type svcModule struct{}

func (svcModule) Metadata() extension.ModuleMeta {
	return extension.ModuleMeta{
		ID:       "service",
		Name:     "Service Management",
		Category: "System",
		Tier:     1,
	}
}

func (svcModule) NewBackend() (transaction.Backend, error) {
	return New(), nil
}

func (svcModule) Diagnose() []extension.Problem {
	return nil
}
