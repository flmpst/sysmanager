package transaction

import "fmt"

type Backend interface {
	Name() string
	CanHandle(action Action) bool
	NewAction(action Action) (ActionHandler, error)
}

func newHandler(backends []Backend, act Action) (ActionHandler, error) {
	for _, b := range backends {
		if b.CanHandle(act) {
			return b.NewAction(act)
		}
	}
	return nil, fmt.Errorf("no backend can handle action %s:%s", act.Type, act.Target)
}
