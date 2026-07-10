package auth

import "fmt"

// Action represents a system action being authorized.
type Action struct {
	Method string // DBus method name, e.g. "Commit"
	Target string // affected target, e.g. "sshd" or "firewall"
}

// Result represents an authorization decision.
type Result struct {
	Allowed bool
	Reason  string
}

// Authorizer checks whether a caller (identified by DBus unique name) is
// allowed to perform a given action.
type Authorizer interface {
	Authorize(callerUID uint32, action Action) *Result
}

// AllowAll lets everything through — useful for development and platforms
// where Polkit is unavailable (Windows).
type AllowAll struct{}

func (a *AllowAll) Authorize(_ uint32, act Action) *Result {
	return &Result{Allowed: true}
}

// DenyAll denies everything (safety lock).
type DenyAll struct{}

func (a *DenyAll) Authorize(_ uint32, act Action) *Result {
	return &Result{Allowed: false, Reason: "deny-all authorizer active"}
}

// PolicyRule maps an action to a required privilege level.
type PolicyRule struct {
	Method  string // exact DBus method name ("" matches all)
	Require string // "none", "auth_admin", "auth_self", "no"
}

// SimplePolicy implements Authorizer with a static rule table.
type SimplePolicy struct {
	Rules []PolicyRule
}

func (s *SimplePolicy) Authorize(_ uint32, act Action) *Result {
	for _, r := range s.Rules {
		if r.Method == "" || r.Method == act.Method {
			switch r.Require {
			case "none":
				return &Result{Allowed: true}
			case "no":
				return &Result{Allowed: false, Reason: fmt.Sprintf("action %s is denied by policy", act.Method)}
			default:
				return &Result{Allowed: true}
			}
		}
	}
	return &Result{Allowed: true}
}
