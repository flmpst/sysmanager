package auth

import (
	"fmt"

	"github.com/flmpst/sysmanager/libsyscore/log"
	"github.com/godbus/dbus/v5"
)

// Action represents a system action being authorized.
type Action struct {
	Method string            // DBus method name, e.g. "Commit"
	Target string            // affected target, e.g. "sshd" or "firewall"
	Extra  map[string]string // extra context passed to polkit (e.g. "action_type" for AddAction)
}

// Result represents an authorization decision.
type Result struct {
	Allowed bool
	Reason  string
}

// Authorizer checks whether a caller (identified by its DBus sender unique
// name) is allowed to perform a given action.
type Authorizer interface {
	Authorize(sender dbus.Sender, action Action) *Result
}

// AllowAll lets everything through — useful for development and platforms
// where Polkit is unavailable.
type AllowAll struct{}

func (a *AllowAll) Authorize(_ dbus.Sender, act Action) *Result {
	return &Result{Allowed: true}
}

// DenyAll denies everything (safety lock).
type DenyAll struct{}

func (a *DenyAll) Authorize(_ dbus.Sender, act Action) *Result {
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

func (s *SimplePolicy) Authorize(_ dbus.Sender, act Action) *Result {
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

// --- Polkit ---

const (
	polkitBusName = "org.freedesktop.PolicyKit1"
	polkitPath    = "/org/freedesktop/PolicyKit1/Authority"
	polkitIface   = "org.freedesktop.PolicyKit1.Authority"

	// checkFlagAllowUserInteraction lets polkit pop an authentication
	// dialog in the caller's session when needed.
	checkFlagAllowUserInteraction = uint32(1)
)

type polkitSubject struct {
	Kind    string
	Details map[string]dbus.Variant
}

type polkitAuthResult struct {
	IsAuthorized bool
	IsChallenge  bool
	Details      map[string]string
}

// PolkitAuthorizer authorizes callers via the polkit authority on the
// system bus. The polkit action ID is "org.flmp.SysManager.<Method>".
type PolkitAuthorizer struct {
	conn *dbus.Conn
}

// NewPolkit returns a PolkitAuthorizer, or nil when the system bus (and
// therefore the polkit authority) cannot be reached.
func NewPolkit() *PolkitAuthorizer {
	conn, err := dbus.ConnectSystemBus()
	if err != nil {
		return nil
	}
	return &PolkitAuthorizer{conn: conn}
}

func (p *PolkitAuthorizer) Close() {
	if p.conn != nil {
		p.conn.Close()
	}
}

// ActionID maps a DBus method to its polkit action ID.
func ActionID(method string) string {
	return "org.flmp.SysManager." + method
}

func (p *PolkitAuthorizer) Authorize(sender dbus.Sender, act Action) *Result {
	if p.conn == nil {
		return &Result{Allowed: true, Reason: "polkit unavailable"}
	}
	if sender == "" {
		return &Result{Allowed: false, Reason: "cannot identify caller"}
	}

	// resolve sender unique name → unix uid
	var uid uint32
	err := p.conn.BusObject().Call("org.freedesktop.DBus.GetConnectionUnixUser", 0, string(sender)).Store(&uid)
	if err != nil {
		log.Warn("polkit: resolve sender uid failed", "sender", sender, "err", err)
		return &Result{Allowed: false, Reason: fmt.Sprintf("cannot resolve caller uid: %v", err)}
	}

	subject := polkitSubject{
		Kind: "unix-user",
		Details: map[string]dbus.Variant{
			"uid": dbus.MakeVariant(uid),
		},
	}
	details := map[string]string{}
	if act.Target != "" {
		details["target"] = act.Target
	}
	for k, v := range act.Extra {
		details[k] = v
	}

	var res polkitAuthResult
	obj := p.conn.Object(polkitBusName, polkitPath)
	call := obj.Call(polkitIface+".CheckAuthorization", 0,
		subject, ActionID(act.Method), details, checkFlagAllowUserInteraction, "")
	if call.Err != nil {
		// polkit authority not reachable — fail open with a loud warning so
		// minimal/dev systems without polkit stay usable.
		log.Warn("polkit: CheckAuthorization failed, allowing", "action", act.Method, "err", call.Err)
		return &Result{Allowed: true, Reason: fmt.Sprintf("polkit check failed: %v", call.Err)}
	}
	if err := call.Store(&res); err != nil {
		log.Warn("polkit: decode result failed, allowing", "action", act.Method, "err", err)
		return &Result{Allowed: true, Reason: fmt.Sprintf("polkit decode failed: %v", err)}
	}

	if !res.IsAuthorized {
		reason := fmt.Sprintf("not authorized for %s", ActionID(act.Method))
		if res.IsChallenge {
			reason += " (authentication required or dismissed)"
		}
		return &Result{Allowed: false, Reason: reason}
	}
	return &Result{Allowed: true}
}
