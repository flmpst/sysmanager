package hardware

import "github.com/flmpst/sysmanager/libsyscore/state"

type Backend interface {
	Detect() (*state.HardwareState, error)
	GPU() ([]state.HardwareDevice, error)
	Network() ([]state.HardwareDevice, error)
	Audio() ([]state.HardwareDevice, error)
}
