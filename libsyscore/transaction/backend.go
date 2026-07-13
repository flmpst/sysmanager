package transaction

import "codeberg.org/flmp/sysmanager/libsyscore/state"

type Backend interface {
	Name() string
	CanHandle(action Action) bool
	Validate(action Action, current *state.SystemState) error
	Plan(current *state.SystemState, action Action) (*state.SystemState, error)
	Apply(current *state.SystemState, action Action) (*state.SystemState, error)
	Revert(current *state.SystemState, action Action) (*state.SystemState, error)
}

func handlerFor(backends []Backend, act Action) (Backend, bool) {
	for _, b := range backends {
		if b.CanHandle(act) {
			return b, true
		}
	}
	return nil, false
}
