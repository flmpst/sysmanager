package packagekit

import (
	"codeberg.org/flmp/sysmanager/libsyscore/extension"
	"codeberg.org/flmp/sysmanager/libsyscore/transaction"
)

func init() {
	extension.Register(packagekitModule{})
}

type packagekitModule struct{}

func (packagekitModule) Metadata() extension.ModuleMeta {
	return extension.ModuleMeta{
		ID:       "package",
		Name:     "Package Management (PackageKit)",
		Category: "System",
		Tier:     1,
	}
}

func (packagekitModule) NewBackend() (transaction.Backend, error) {
	return New(), nil
}

func (packagekitModule) Diagnose() []extension.Problem {
	return nil
}
