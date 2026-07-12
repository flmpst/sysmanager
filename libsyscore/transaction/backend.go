package transaction

import "codeberg.org/flmp/sysmanager/libsyscore/state"

type Backend interface {
	Name() string
	Validate(action Action, current *state.SystemState) error
	Plan(current *state.SystemState, action Action) (*state.SystemState, error)
	Apply(current *state.SystemState, action Action) (*state.SystemState, error)
	Revert(current *state.SystemState, action Action) (*state.SystemState, error)
}
