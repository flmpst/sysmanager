package service

import "github.com/flmpst/sysmanager/libsyscore/state"

type Backend interface {
	List() ([]state.ServiceState, error)
	Enable(name string) error
	Disable(name string) error
	Start(name string) error
	Stop(name string) error
	Status(name string) (*state.ServiceState, error)
}
