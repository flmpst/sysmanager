package auth

import (
	"testing"
)

func TestAllowAll(t *testing.T) {
	a := &AllowAll{}
	r := a.Authorize("", Action{Method: "Commit", Target: "anything"})
	if !r.Allowed {
		t.Fatal("AllowAll should allow everything")
	}
}

func TestDenyAll(t *testing.T) {
	a := &DenyAll{}
	r := a.Authorize("", Action{Method: "BeginTransaction", Target: ""})
	if r.Allowed {
		t.Fatal("DenyAll should deny everything")
	}
	if r.Reason == "" {
		t.Fatal("DenyAll should provide a reason")
	}
}

func TestSimplePolicyAllow(t *testing.T) {
	a := &SimplePolicy{
		Rules: []PolicyRule{
			{Method: "Commit", Require: "auth_admin"},
		},
	}
	r := a.Authorize("", Action{Method: "Commit", Target: ""})
	if !r.Allowed {
		t.Fatal("SimplePolicy should allow Commit with auth_admin rule")
	}
}

func TestSimplePolicyDeny(t *testing.T) {
	a := &SimplePolicy{
		Rules: []PolicyRule{
			{Method: "DeleteSystemPackage", Require: "no"},
		},
	}
	r := a.Authorize("", Action{Method: "DeleteSystemPackage", Target: "kernel"})
	if r.Allowed {
		t.Fatal("SimplePolicy should deny with no rule")
	}
	if r.Reason == "" {
		t.Fatal("should provide reason for denial")
	}
}

func TestSimplePolicyNoMatchDefaultsAllow(t *testing.T) {
	a := &SimplePolicy{
		Rules: []PolicyRule{
			{Method: "Commit", Require: "auth_admin"},
		},
	}
	r := a.Authorize("", Action{Method: "History", Target: ""})
	if !r.Allowed {
		t.Fatal("unmatched methods should default to allow")
	}
}

func TestSimplePolicyEmptyRuleAllowsAll(t *testing.T) {
	a := &SimplePolicy{
		Rules: []PolicyRule{
			{Method: "", Require: "none"},
		},
	}
	for _, m := range []string{"Commit", "History", "BeginTransaction"} {
		r := a.Authorize("", Action{Method: m, Target: ""})
		if !r.Allowed {
			t.Fatalf("empty method rule should match all, got deny on %s", m)
		}
	}
}
