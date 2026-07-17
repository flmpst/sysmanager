package transaction

import "codeberg.org/flmp/sysmanager/libsyscore/state"

// ActionHandler is the interface each action type implements.
// Backends create these via Backend.NewAction().
type ActionHandler interface {
	Type() ActionType
	Target() string
	Description() string
	Validate(current *state.SystemState) error
	Plan(current *state.SystemState) (*state.SystemState, error)
	Apply(current *state.SystemState) (*state.SystemState, error)
	Revert(current *state.SystemState) (*state.SystemState, error)
}

// BaseAction holds common fields for all action implementations.
type BaseAction struct {
	ActType   ActionType        `json:"type"`
	ActTarget string            `json:"target"`
	Params    map[string]string `json:"params,omitempty"`
}

func (a BaseAction) Type() ActionType { return a.ActType }
func (a BaseAction) Target() string   { return a.ActTarget }
func (a BaseAction) Description() string {
	return string(a.ActType) + " " + a.ActTarget
}
