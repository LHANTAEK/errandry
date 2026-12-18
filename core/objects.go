// Package core implements Errandry Core 0.1: the signed objects and the
// three procedures (activate, decide, revoke) over an explicit state value.
// It performs no I/O. Bindings supply time, storage and resource handling.
package core

import (
	"crypto/ecdsa"
	"errors"
	"regexp"
	"sort"

	"github.com/LHANTAEK/errandry/internal/jose"
)

// JWS types (core 3.1).
const (
	TypGrant      = "errandry-grant+jws"
	TypInvocation = "errandry-invocation+jws"
	TypApproval   = "errandry-approval+jws"
	TypRevocation = "errandry-revocation+jws"
	TypReceipt    = "errandry-receipt+jws"
	Version       = "0.1"
)

var (
	reIdent   = regexp.MustCompile(`^[A-Za-z0-9_-]{16,128}$`)
	reHash    = regexp.MustCompile(`^[A-Za-z0-9_-]{43}$`)
	reShortID = regexp.MustCompile(`^[a-z0-9_]{1,32}$`)
	reUnit    = regexp.MustCompile(`^[a-z0-9_]{1,16}$`)
)

// schemaErr carries the reason code a parse failure maps to.
type schemaErr struct{ reason string }

func (e *schemaErr) Error() string { return e.reason }

var (
	errMalformed = &schemaErr{RMalformed}
	errVersion   = &schemaErr{RUnsupportedVersion}
)

func reasonOf(err error) string {
	var se *schemaErr
	if errors.As(err, &se) {
		return se.reason
	}
	return RMalformed
}

// obj is a helper for reading a closed-schema JSON object.
type obj struct {
	m    map[string]any
	seen map[string]bool
	bad  bool
}

func newObj(m map[string]any) *obj { return &obj{m: m, seen: map[string]bool{}} }

func (o *obj) str(k string, required bool) string {
	o.seen[k] = true
	v, ok := o.m[k]
	if !ok {
		if required {
			o.bad = true
		}
		return ""
	}
	s, ok := v.(string)
	if !ok {
		o.bad = true
	}
	return s
}

func (o *obj) num(k string, required bool) (int64, bool) {
	o.seen[k] = true
	v, ok := o.m[k]
	if !ok {
		if required {
			o.bad = true
		}
		return 0, false
	}
	n, ok := v.(int64)
	if !ok {
		o.bad = true
	}
	return n, true
}

func (o *obj) list(k string, required bool) ([]any, bool) {
	o.seen[k] = true
	v, ok := o.m[k]
	if !ok {
		if required {
			o.bad = true
		}
		return nil, false
	}
	l, ok := v.([]any)
	if !ok {
		o.bad = true
	}
	return l, true
}

func (o *obj) object(k string, required bool) (map[string]any, bool) {
	o.seen[k] = true
	v, ok := o.m[k]
	if !ok {
		if required {
			o.bad = true
		}
		return nil, false
	}
	m, ok := v.(map[string]any)
	if !ok {
		o.bad = true
	}
	return m, true
}

// done reports whether the object matched its closed schema.
func (o *obj) done() bool {
	for k := range o.m {
		if !o.seen[k] {
			return false
		}
	}
	return !o.bad
}

// common reads ver and iat and returns the version error if ver is wrong.
func (o *obj) common() (int64, error) {
	ver := o.str("ver", true)
	iat, _ := o.num("iat", true)
	if o.bad {
		return 0, errMalformed
	}
	if ver != Version {
		return 0, errVersion
	}
	if iat < 0 {
		return 0, errMalformed
	}
	return iat, nil
}

func stringList(l []any, min, max int, valid func(string) bool) ([]string, bool) {
	if len(l) < min || len(l) > max {
		return nil, false
	}
	seen := map[string]bool{}
	out := make([]string, 0, len(l))
	for _, e := range l {
		s, ok := e.(string)
		if !ok || seen[s] || (valid != nil && !valid(s)) {
			return nil, false
		}
		seen[s] = true
		out = append(out, s)
	}
	return out, true
}

// Test is one constraint test (core 4.3). Value is kept as parsed JSON; its
// shape is judged when the test is evaluated.
type Test struct {
	Op    string
	Value any
}

// Permission is core 4.1.
type Permission struct {
	ID          string
	Resource    string
	Actions     []string
	Constraints map[string]Test
	Allowances  []string
}

// Allowance is core 4.4.
type Allowance struct {
	ID       string
	Unit     string
	Limit    int64
	PerOp    int64
	HasPerOp bool
}

// Grant is a parsed grant. The signature may or may not have been verified.
type Grant struct {
	JWS, Hash          string
	Kid                string
	Jti, Iss, Sub, Aud string
	SubKey             *ecdsa.PublicKey
	Iat, Nbf, Exp      int64
	Permissions        []Permission
	Allowances         []Allowance
	Replaces           []string
	Requires           []string
	parsed             *jose.Parsed
}

const maxGrantLife = 2592000

// ParseGrant checks encoding, version and schema (core 3 and 4). It does not
// verify the signature or anything that depends on enforcer state.
func ParseGrant(jws string) (*Grant, error) {
	p, err := jose.Parse(jws, TypGrant)
	if err != nil {
		return nil, errMalformed
	}
	o := newObj(p.Payload)
	iat, err := o.common()
	if err != nil {
		return nil, err
	}
	g := &Grant{JWS: jws, Hash: p.Ref(), Kid: p.Kid, Iat: iat, parsed: p}
	g.Jti = o.str("jti", true)
	g.Iss = o.str("iss", true)
	g.Sub = o.str("sub", true)
	g.Aud = o.str("aud", true)
	g.Nbf, _ = o.num("nbf", true)
	g.Exp, _ = o.num("exp", true)
	jwk, _ := o.object("sub_jwk", true)
	perms, _ := o.list("permissions", true)
	allows, hasAllows := o.list("allowances", false)
	repl, hasRepl := o.list("replaces", false)
	reqs, hasReqs := o.list("requires", false)
	if !o.done() {
		return nil, errMalformed
	}
	if !reIdent.MatchString(g.Jti) || !reHash.MatchString(g.Iss) || !reHash.MatchString(g.Sub) ||
		len(g.Aud) < 1 || len(g.Aud) > 512 {
		return nil, errMalformed
	}
	if !(g.Iat <= g.Nbf && g.Nbf < g.Exp) || g.Exp-g.Nbf > maxGrantLife {
		return nil, errMalformed
	}
	if g.SubKey, err = parseJWK(jwk); err != nil || jose.Thumbprint(g.SubKey) != g.Sub {
		return nil, errMalformed
	}
	// Allowances first, so permissions can refer to them.
	allowIDs := map[string]bool{}
	if hasAllows {
		if len(allows) < 1 || len(allows) > 64 {
			return nil, errMalformed
		}
		for _, e := range allows {
			m, ok := e.(map[string]any)
			if !ok {
				return nil, errMalformed
			}
			ao := newObj(m)
			a := Allowance{ID: ao.str("id", true), Unit: ao.str("unit", true)}
			a.Limit, _ = ao.num("limit", true)
			a.PerOp, a.HasPerOp = ao.num("per_op", false)
			if !ao.done() || !reShortID.MatchString(a.ID) || !reUnit.MatchString(a.Unit) ||
				a.Limit < 0 || a.PerOp < 0 || allowIDs[a.ID] {
				return nil, errMalformed
			}
			allowIDs[a.ID] = true
			g.Allowances = append(g.Allowances, a)
		}
	}
	if len(perms) < 1 || len(perms) > 64 {
		return nil, errMalformed
	}
	permIDs := map[string]bool{}
	for _, e := range perms {
		m, ok := e.(map[string]any)
		if !ok {
			return nil, errMalformed
		}
		po := newObj(m)
		pm := Permission{ID: po.str("id", true), Resource: po.str("resource", true)}
		acts, _ := po.list("actions", true)
		cons, hasCons := po.object("constraints", false)
		pal, hasPal := po.list("allowances", false)
		if !po.done() || !reShortID.MatchString(pm.ID) || permIDs[pm.ID] ||
			len(pm.Resource) < 1 || len(pm.Resource) > 1024 {
			return nil, errMalformed
		}
		permIDs[pm.ID] = true
		if pm.Actions, ok = stringList(acts, 1, 32, func(s string) bool { return len(s) >= 1 && len(s) <= 64 }); !ok {
			return nil, errMalformed
		}
		if hasCons {
			if len(cons) < 1 || len(cons) > 32 {
				return nil, errMalformed
			}
			pm.Constraints = map[string]Test{}
			for name, tv := range cons {
				tm, ok := tv.(map[string]any)
				if !ok {
					return nil, errMalformed
				}
				to := newObj(tm)
				op := to.str("op", true)
				to.seen["value"] = true
				val, hasVal := tm["value"]
				if !to.done() || !hasVal {
					return nil, errMalformed
				}
				pm.Constraints[name] = Test{Op: op, Value: val}
			}
		}
		if hasPal {
			if pm.Allowances, ok = stringList(pal, 1, 8, func(s string) bool { return allowIDs[s] }); !ok {
				return nil, errMalformed
			}
		}
		g.Permissions = append(g.Permissions, pm)
	}
	if hasRepl {
		var ok bool
		if g.Replaces, ok = stringList(repl, 1, 64, func(s string) bool { return reIdent.MatchString(s) && s != g.Jti }); !ok {
			return nil, errMalformed
		}
	}
	if hasReqs {
		var ok bool
		if g.Requires, ok = stringList(reqs, 1, 4, func(s string) bool { return s == "sponsor" }); !ok {
			return nil, errMalformed
		}
	}
	return g, nil
}

func parseJWK(m map[string]any) (*ecdsa.PublicKey, error) {
	o := newObj(m)
	j := jose.PublicJWK{Kty: o.str("kty", true), Crv: o.str("crv", true), X: o.str("x", true), Y: o.str("y", true)}
	if !o.done() {
		return nil, errMalformed
	}
	return jose.FromJWK(j)
}

// JWKMap converts a public key to the JSON object form used inside objects.
func JWKMap(pub *ecdsa.PublicKey) map[string]any {
	j := jose.ToJWK(pub)
	return map[string]any{"kty": j.Kty, "crv": j.Crv, "x": j.X, "y": j.Y}
}

// Invocation is core 6.1.
type Invocation struct {
	JWS, Kid              string
	Iat                   int64
	Iss, Grant, OpID, Aud string
	Resource, Action      string
	Args                  map[string]any
	Channel               map[string]any
	Approval              string
	Evidence              []string
	OpHash                string
	parsed                *jose.Parsed
}

// ParseInvocation checks encoding, version and schema.
func ParseInvocation(jws string) (*Invocation, error) {
	p, err := jose.Parse(jws, TypInvocation)
	if err != nil {
		return nil, errMalformed
	}
	o := newObj(p.Payload)
	iat, err := o.common()
	if err != nil {
		return nil, err
	}
	in := &Invocation{JWS: jws, Kid: p.Kid, Iat: iat, parsed: p}
	in.Iss = o.str("iss", true)
	in.Grant = o.str("grant", true)
	in.OpID = o.str("op_id", true)
	in.Aud = o.str("aud", true)
	in.Resource = o.str("resource", true)
	in.Action = o.str("action", true)
	in.Args, _ = o.object("args", true)
	in.Channel, _ = o.object("channel", true)
	_, hasApproval := o.m["approval"]
	in.Approval = o.str("approval", false)
	ev, hasEv := o.list("evidence", false)
	if !o.done() {
		return nil, errMalformed
	}
	if !reHash.MatchString(in.Iss) || !reHash.MatchString(in.Grant) || !reIdent.MatchString(in.OpID) ||
		len(in.Aud) < 1 || len(in.Aud) > 512 || len(in.Resource) < 1 || len(in.Resource) > 4200 ||
		len(in.Action) < 1 || len(in.Action) > 64 {
		return nil, errMalformed
	}
	if kind, ok := in.Channel["kind"].(string); !ok || kind == "" {
		return nil, errMalformed
	}
	if hasApproval && !reHash.MatchString(in.Approval) {
		return nil, errMalformed
	}
	if hasEv {
		var ok bool
		if in.Evidence, ok = stringList(ev, 1, 4, reHash.MatchString); !ok {
			return nil, errMalformed
		}
	}
	in.OpHash, err = jose.HashObject(map[string]any{
		"action": in.Action, "args": in.Args, "aud": in.Aud,
		"grant": in.Grant, "op_id": in.OpID, "resource": in.Resource,
	})
	if err != nil {
		return nil, errMalformed
	}
	return in, nil
}

// Approval is core 6.2.
type Approval struct {
	JWS, Hash, Kid                     string
	Iat, Exp                           int64
	Jti, Iss, Aud, Grant, OpHash, Term string
	parsed                             *jose.Parsed
}

// ParseApproval checks encoding, version and schema.
func ParseApproval(jws string) (*Approval, error) {
	p, err := jose.Parse(jws, TypApproval)
	if err != nil {
		return nil, errMalformed
	}
	o := newObj(p.Payload)
	iat, err := o.common()
	if err != nil {
		return nil, err
	}
	a := &Approval{JWS: jws, Hash: p.Ref(), Kid: p.Kid, Iat: iat, parsed: p}
	a.Jti = o.str("jti", true)
	a.Iss = o.str("iss", true)
	a.Aud = o.str("aud", true)
	a.Grant = o.str("grant", true)
	a.OpHash = o.str("op_hash", true)
	a.Term = o.str("terms", true)
	a.Exp, _ = o.num("exp", true)
	if !o.done() || !reIdent.MatchString(a.Jti) || !reHash.MatchString(a.Iss) ||
		!reHash.MatchString(a.Grant) || !reHash.MatchString(a.OpHash) || !reHash.MatchString(a.Term) ||
		len(a.Aud) < 1 || len(a.Aud) > 512 || !(a.Iat < a.Exp) || a.Exp-a.Iat > 900 {
		return nil, errMalformed
	}
	return a, nil
}

// Revocation is core 7.1.
type Revocation struct {
	Kid           string
	Iat           int64
	Iss, Aud, Jti string
	All           bool
	parsed        *jose.Parsed
}

// ParseRevocation checks encoding, version and schema.
func ParseRevocation(jws string) (*Revocation, error) {
	p, err := jose.Parse(jws, TypRevocation)
	if err != nil {
		return nil, errMalformed
	}
	o := newObj(p.Payload)
	iat, err := o.common()
	if err != nil {
		return nil, err
	}
	r := &Revocation{Kid: p.Kid, Iat: iat, parsed: p}
	r.Iss = o.str("iss", true)
	r.Aud = o.str("aud", true)
	_, hasJti := o.m["jti"]
	r.Jti = o.str("jti", false)
	o.seen["all"] = true
	allV, hasAll := o.m["all"]
	if !o.done() || !reHash.MatchString(r.Iss) || len(r.Aud) < 1 || len(r.Aud) > 512 || hasJti == hasAll {
		return nil, errMalformed
	}
	if hasJti && !reIdent.MatchString(r.Jti) {
		return nil, errMalformed
	}
	if hasAll {
		if b, ok := allV.(bool); !ok || !b {
			return nil, errMalformed
		}
		r.All = true
	}
	return r, nil
}

// Terms builds the terms object of core 6.2.
func Terms(facts map[string]any, effects []string, charges map[string]int64) map[string]any {
	eff := append([]string(nil), effects...)
	sort.Strings(eff)
	effAny := make([]any, len(eff))
	for i, e := range eff {
		effAny[i] = e
	}
	ch := map[string]any{}
	for k, v := range charges {
		ch[k] = v
	}
	f := map[string]any{}
	for k, v := range facts {
		f[k] = v
	}
	return map[string]any{"charges": ch, "effects": effAny, "facts": f}
}
