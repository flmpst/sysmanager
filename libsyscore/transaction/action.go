package transaction

import "github.com/flmpst/sysmanager/libsyscore/state"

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
	// Rollbackable reports whether Revert can faithfully undo this action.
	// Actions outside the rollback boundary (e.g. firmware flashes, changes
	// to user data or databases) must return false so that Manager.Rollback
	// refuses instead of silently leaving the system in an unknown state.
	Rollbackable() bool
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

// Rollbackable defaults to true: every in-scope action (packages, services,
// config files, semantic config) has a working Revert. Override on the
// embedding action to opt out.
func (a BaseAction) Rollbackable() bool { return true }
