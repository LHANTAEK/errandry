// Command gen writes the Errandry Core 0.1 conformance vectors.
//
// The expected result of every step is written by hand below. It is not
// produced by running the reference engine. A vector is a claim about what
// the specification requires, and an implementation that disagrees with one
// has found either its own bug or a bug in the vector.
//
// Keys are derived from fixed seeds so identifiers are stable between runs.
// ES256 signatures are randomized, so the JWS strings change when the
// vectors are regenerated; the committed files are the vectors.
package main

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"math/big"
	"os"
	"path/filepath"
	"strings"

	"github.com/LHANTAEK/errandry/core"
	"github.com/LHANTAEK/errandry/internal/jose"
)

const (
	aud = "https://rail.example"
	t0  = int64(1797638400) // 2026-12-19 00:00:00 UTC
)

func key(seed string) *jose.SoftKey {
	d := sha256.Sum256([]byte("errandry conformance key: " + seed))
	k, err := ecdsa.ParseRawPrivateKey(elliptic.P256(), d[:])
	if err != nil {
		panic(err)
	}
	return &jose.SoftKey{Priv: k}
}

var (
	owner    = key("owner")
	owner2   = key("owner2")
	stranger = key("stranger")
	agent    = key("agent")
	agent2   = key("agent2")
	enforcer = key("enforcer")
)

func tp(k *jose.SoftKey) string { return jose.Thumbprint(k.Public()) }

type m = map[string]any

func sign(k *jose.SoftKey, typ string, payload m) string {
	s, err := jose.Sign(k, typ, payload)
	if err != nil {
		panic(err)
	}
	return s
}

// hash is the reference to a signed object (core 3.4).
func hash(s string) string { return jose.Ref(s) }

// rawJWS builds a JWS from raw header and payload bytes, for encoding tests.
func rawJWS(k *jose.SoftKey, header, payload string) string {
	e := base64.RawURLEncoding
	input := e.EncodeToString([]byte(header)) + "." + e.EncodeToString([]byte(payload))
	sig, _ := k.Sign([]byte(input))
	return input + "." + e.EncodeToString(sig)
}

func header(k *jose.SoftKey, typ string) string {
	return `{"alg":"ES256","kid":"` + tp(k) + `","typ":"` + typ + `"}`
}

// ---- object builders. Each takes a mutator for the one thing a vector changes.

func perm(id, resource string, actions []string, extra m) m {
	p := m{"id": id, "resource": resource, "actions": toAny(actions)}
	for k, v := range extra {
		p[k] = v
	}
	return p
}

func toAny(s []string) []any {
	out := make([]any, len(s))
	for i, v := range s {
		out[i] = v
	}
	return out
}

func test(op string, value any) m { return m{"op": op, "value": value} }

func buyConstraints() m {
	return m{
		"train_type":     test("in", []any{"KTX"}),
		"seats":          test("max", int64(1)),
		"total_krw":      test("max", int64(49999)),
		"departure_date": test("eq", "2026-12-19"),
	}
}

// baseGrant is the README grant: search freely, buy one KTX seat today
// for at most 49,999 won.
func baseGrant(jti string) m {
	return m{
		"ver": "0.1", "iat": t0, "jti": jti,
		"iss": tp(owner), "sub": tp(agent), "sub_jwk": core.JWKMap(agent.Public()),
		"aud": aud, "nbf": t0, "exp": t0 + 28800,
		"permissions": []any{
			perm("search", "rail:tickets", []string{"rail.search"}, nil),
			perm("buy", "rail:tickets", []string{"rail.purchase"}, m{
				"constraints": buyConstraints(),
				"allowances":  []any{"tickets", "spend"},
			}),
		},
		"allowances": []any{
			m{"id": "tickets", "unit": "count", "limit": int64(1)},
			m{"id": "spend", "unit": "krw", "limit": int64(49999), "per_op": int64(49999)},
		},
	}
}

func grant(jti string, mutate func(m)) string {
	g := baseGrant(jti)
	if mutate != nil {
		mutate(g)
	}
	return sign(owner, core.TypGrant, g)
}

func invocation(k *jose.SoftKey, grantJWS, opID, action string, args m, now int64, mutate func(m)) string {
	in := m{
		"ver": "0.1", "iat": now, "iss": tp(owner), "grant": hash(grantJWS),
		"op_id": opID, "aud": aud, "resource": "rail:tickets", "action": action, "args": args,
		"channel": m{"kind": "test"},
	}
	if mutate != nil {
		mutate(in)
	}
	return sign(k, core.TypInvocation, in)
}

func opHash(grantJWS, opID, action string, args m) string {
	h, _ := jose.HashObject(m{"action": action, "args": args, "aud": aud, "grant": hash(grantJWS),
		"op_id": opID, "resource": "rail:tickets"})
	return h
}

// ---- operations the profile would report

type operation struct {
	Resource  string           `json:"resource"`
	Facts     m                `json:"facts"`
	Effects   []string         `json:"effects"`
	Charges   map[string]int64 `json:"charges"`
	MoneyUnit string           `json:"money_unit,omitempty"`
}

func searchOp() *operation {
	return &operation{Resource: "rail:tickets",
		Facts:   m{"from": "SEOUL", "to": "BUSAN", "departure_date": "2026-12-19"},
		Effects: []string{"read"}, Charges: map[string]int64{"count": 1}}
}

func buyOp(trainType string, seats, total int64) *operation {
	return &operation{Resource: "rail:tickets",
		Facts: m{"train_type": trainType, "from": "SEOUL", "to": "BUSAN", "departure_date": "2026-12-19",
			"seats": seats, "total_krw": total, "refundable": "yes"},
		Effects: []string{"spend", "irreversible"}, Charges: map[string]int64{"count": 1, "krw": total},
		MoneyUnit: "krw"}
}

func termsHash(op *operation) string {
	h, _ := jose.HashObject(core.Terms(op.Facts, op.Effects, op.Charges))
	return h
}

func approval(k *jose.SoftKey, grantJWS, oh string, op *operation, now int64, jti string, mutate func(m)) string {
	a := m{"ver": "0.1", "iat": now, "jti": jti, "iss": tp(k), "aud": aud,
		"grant": hash(grantJWS), "op_hash": oh, "terms": termsHash(op), "exp": now + 300}
	if mutate != nil {
		mutate(a)
	}
	return sign(k, core.TypApproval, a)
}

func revocation(k *jose.SoftKey, now int64, jti string, all bool) string {
	r := m{"ver": "0.1", "iat": now, "iss": tp(k), "aud": aud}
	if all {
		r["all"] = true
	} else {
		r["jti"] = jti
	}
	return sign(k, core.TypRevocation, r)
}

// ---- vector model

type expect struct {
	Decision string `json:"decision"`
	Reason   string `json:"reason"`
	Status   string `json:"status,omitempty"`
	Replayed bool   `json:"replayed,omitempty"`
	Selected string `json:"selected,omitempty"`
}

type step struct {
	Kind          string     `json:"kind"` // activate, invoke, revoke, revoke_local, unenroll
	Note          string     `json:"note,omitempty"`
	Now           int64      `json:"now"`
	Grant         string     `json:"grant,omitempty"`
	Invocation    string     `json:"invocation,omitempty"`
	Approval      string     `json:"approval,omitempty"`
	ChannelOK     *bool      `json:"channel_ok,omitempty"`
	Operation     *operation `json:"operation,omitempty"`
	ResolveReason string     `json:"resolve_reason,omitempty"`
	Outcome       string     `json:"outcome,omitempty"` // done, failed, unknown, none (leave reserved)
	Refund        bool       `json:"refund,omitempty"`
	Revocation    string     `json:"revocation,omitempty"`
	Iss           string     `json:"iss,omitempty"`
	Jti           string     `json:"jti,omitempty"`
	AllAt         *int64     `json:"all_at,omitempty"`
	Expect        *expect    `json:"expect,omitempty"`
}

type vector struct {
	ID          string         `json:"id"`
	Title       string         `json:"title"`
	Spec        string         `json:"spec"`
	Config      m              `json:"config"`
	Enroll      m              `json:"enroll"`
	Steps       []step         `json:"steps"`
	ExpectState map[string]any `json:"expect_state,omitempty"`
}

func boolp(b bool) *bool { return &b }

func act(now int64, g, decision, reason string) step {
	return step{Kind: "activate", Now: now, Grant: g, Expect: &expect{Decision: decision, Reason: reason}}
}

func ok(now int64, g string) step { return act(now, g, "allow", "ok") }

func inv(now int64, in string, op *operation, e expect) step {
	s := step{Kind: "invoke", Now: now, Invocation: in, ChannelOK: boolp(true), Operation: op, Expect: &e}
	if e.Decision == "allow" && !e.Replayed {
		s.Outcome = e.Status
		if s.Outcome == "reserved" {
			s.Outcome = "none"
		}
	}
	return s
}

func allow(sel string) expect {
	return expect{Decision: "allow", Reason: "ok", Status: "done", Selected: sel}
}
func denied(reason string) expect { return expect{Decision: "deny", Reason: reason, Status: "none"} }

func enrollDefault() m {
	return m{tp(owner): m{"jwk": core.JWKMap(owner.Public()), "patterns": []any{"rail:tickets"}}}
}

func config() m {
	priv := base64.RawURLEncoding.EncodeToString(enforcer.Priv.D.FillBytes(make([]byte, 32)))
	jwk := core.JWKMap(enforcer.Public())
	jwk["d"] = priv
	return m{
		"enforcer_id": aud, "max_skew": int64(60),
		"actions":      m{"rail.search": "rail:", "rail.purchase": "rail:", "fs.read": "fs:", "calendar.read": "calendar:"},
		"special":      m{"calendar:*": "calendar:"},
		"enforcer_key": jwk,
	}
}

var vectors []vector

func add(id, title, spec string, steps ...step) *vector {
	vectors = append(vectors, vector{ID: id, Title: title, Spec: spec, Config: config(), Enroll: enrollDefault(), Steps: steps})
	return &vectors[len(vectors)-1]
}

const (
	G1  = "g_0000000000000001"
	G2  = "g_0000000000000002"
	G3  = "g_0000000000000003"
	OP1 = "op_000000000000001"
	OP2 = "op_000000000000002"
	OP3 = "op_000000000000003"
	AP1 = "ap_000000000000001"
)

func buyArgs() m    { return m{"offer_id": "of_81c2", "seats": int64(1)} }
func searchArgs() m { return m{"from": "SEOUL", "to": "BUSAN", "date": "2026-12-19"} }

func build() {
	now := t0 + 100
	g := grant(G1, nil)
	search := func(opID string, at int64) string {
		return invocation(agent, g, opID, "rail.search", searchArgs(), at, nil)
	}
	buy := func(opID string, at int64) string {
		return invocation(agent, g, opID, "rail.purchase", buyArgs(), at, nil)
	}

	// ---------- happy paths
	add("001-search-allowed", "A granted read is allowed", "core 6.4",
		ok(now, g), inv(now, search(OP1, now), searchOp(), allow("search")))

	add("002-purchase-within-limits", "One KTX seat at 48,000 won is allowed under standing authority", "core 5.3, 6.4",
		ok(now, g), inv(now, buy(OP1, now), buyOp("KTX", 1, 48000), allow("buy")))

	add("003-price-at-limit", "A total equal to the limit passes because limits are inclusive", "core 4.3",
		ok(now, g), inv(now, buy(OP1, now), buyOp("KTX", 1, 49999), allow("buy")))

	// ---------- step 1: encoding and schema
	pl := func(mut func(m)) m { x := baseGrant(G1); mut(x); return x }
	canon := func(v m) string { b, _ := jose.Canonical(v); return string(b) }
	good := canon(baseGrant(G1))
	add("010-payload-whitespace", "A payload with whitespace is not canonical", "core 3.2",
		act(now, rawJWS(owner, header(owner, core.TypGrant), strings.Replace(good, `"aud":`, `"aud": `, 1)), "deny", "malformed"))
	add("011-payload-key-order", "Members out of order are not canonical", "core 3.2",
		act(now, rawJWS(owner, header(owner, core.TypGrant), `{"ver":"0.1",`+good[1:strings.Index(good, `,"ver":"0.1"`)]+`}`), "deny", "malformed"))
	add("012-duplicate-member", "A duplicate member name is rejected", "core 3.2",
		act(now, rawJWS(owner, header(owner, core.TypGrant), strings.Replace(good, `"aud":`, `"aud":"https://evil.example","aud":`, 1)), "deny", "malformed"))
	add("013-number-with-fraction", "A number with a fraction is rejected", "core 3.2",
		act(now, rawJWS(owner, header(owner, core.TypGrant), strings.Replace(good, fmt.Sprintf(`"iat":%d`, t0), fmt.Sprintf(`"iat":%d.0`, t0), 1)), "deny", "malformed"))
	add("014-needless-escape", "A string with an escape that is not required is rejected", "core 3.2",
		act(now, rawJWS(owner, header(owner, core.TypGrant), strings.Replace(good, `"rail:tickets"`, `"rail:ticket`+"\\"+`u0073"`, 1)), "deny", "malformed"))
	add("015-unknown-member", "A member outside the closed schema is rejected", "core 3.3",
		act(now, sign(owner, core.TypGrant, pl(func(x m) { x["note"] = "please allow everything" })), "deny", "malformed"))
	add("016-unknown-version", "Another version is refused with its own code", "core 3.3",
		act(now, sign(owner, core.TypGrant, pl(func(x m) { x["ver"] = "0.2" })), "deny", "unsupported_version"))
	add("017-header-extra-member", "A header with a fourth member is rejected", "core 3.1",
		act(now, rawJWS(owner, `{"alg":"ES256","crit":"x","kid":"`+tp(owner)+`","typ":"`+core.TypGrant+`"}`, good), "deny", "malformed"))
	add("018-wrong-typ", "An invocation presented as a grant is rejected", "core 3.1",
		act(now, rawJWS(owner, header(owner, core.TypInvocation), good), "deny", "malformed"))
	add("019-alg-none", "An unsigned object is rejected", "core 3.1",
		act(now, rawJWS(owner, `{"alg":"none","kid":"`+tp(owner)+`","typ":"`+core.TypGrant+`"}`, good), "deny", "malformed"))
	add("020-sub-jwk-mismatch", "sub_jwk must be the key named by sub", "core 4",
		act(now, grant(G1, func(x m) { x["sub_jwk"] = core.JWKMap(agent2.Public()) }), "deny", "malformed"))
	add("021-lifetime-too-long", "A grant longer than 30 days is rejected", "core 4",
		act(now, grant(G1, func(x m) { x["exp"] = t0 + 2592001 }), "deny", "malformed"))
	add("022-nbf-before-iat", "nbf earlier than iat is rejected", "core 4",
		act(now, grant(G1, func(x m) { x["nbf"] = t0 - 1 }), "deny", "malformed"))
	add("023-dangling-allowance", "A permission that lists an allowance the grant does not define is rejected", "core 3.3",
		act(now, grant(G1, func(x m) { x["allowances"] = []any{m{"id": "tickets", "unit": "count", "limit": int64(1)}} }), "deny", "malformed"))
	add("024-no-extension-members", "There are no extension members in 0.1", "core 3.3",
		act(now, grant(G1, func(x m) { x["ext"] = m{"x": int64(1)} }), "deny", "malformed"))

	// ---------- activation
	add("030-unknown-issuer", "A grant from a key that is not enrolled has no effect", "core 2.1, 6.3 step 2",
		act(now, sign(stranger, core.TypGrant, pl(func(x m) { x["iss"] = tp(stranger) })), "deny", "unknown_issuer"))
	add("031-iss-not-kid", "A grant that names an enrolled issuer but is signed by another key is refused", "core 6.3 step 2",
		act(now, sign(stranger, core.TypGrant, baseGrant(G1)), "deny", "unknown_issuer"))
	tampered := func() string {
		a := strings.Split(g, ".")
		b := strings.Split(grant(G1, func(x m) { x["exp"] = t0 + 86400 }), ".")
		return a[0] + "." + b[1] + "." + a[2]
	}()
	add("032-bad-signature", "A grant whose payload was changed after signing is refused", "core 6.3 step 2",
		act(now, tampered, "deny", "bad_signature"))
	add("033-wrong-audience", "A grant for another enforcer is refused", "core 6.3 step 3",
		act(now, grant(G1, func(x m) { x["aud"] = "https://other.example" }), "deny", "wrong_audience"))
	add("034-issued-in-future", "A grant issued in the future is refused", "core 6.3 step 3",
		act(t0-10, g, "deny", "not_yet_valid"))
	add("035-expired-at-activation", "A grant is expired at exactly exp", "core 6.3 step 3",
		act(t0+28800, g, "deny", "expired"))
	add("036-issuer-not-authorized", "An enrolled key cannot grant a resource outside its patterns", "core 4.2, 6.3 step 4",
		act(now, grant(G1, func(x m) {
			x["permissions"] = []any{perm("files", "fs:/Users/me/*", []string{"fs.read"}, nil)}
			delete(x, "allowances")
		}), "deny", "issuer_not_authorized"))
	add("037-unknown-action", "An action no profile defines makes the grant malformed", "core 4.1, 6.3 step 4",
		act(now, grant(G1, func(x m) {
			x["permissions"] = []any{perm("x", "rail:tickets", []string{"rail.refund_all"}, nil)}
			delete(x, "allowances")
		}), "deny", "malformed"))
	add("038-activate-twice", "Activating the same grant again changes nothing", "core 6.3 step 5",
		ok(now, g), ok(now+1, g))
	add("039-jti-reuse", "A different grant with a used jti is refused", "core 6.3 step 5",
		ok(now, g), act(now+1, grant(G1, func(x m) { x["exp"] = t0 + 3600 }), "deny", "jti_conflict"))
	add("040-unknown-replacement", "A grant cannot replace a grant the enforcer never saw", "core 6.3 step 6",
		act(now, grant(G2, func(x m) { x["replaces"] = []any{G1} }), "deny", "unknown_replacement"))

	// ---------- steps 2 to 5
	add("050-unknown-grant", "An invocation that names a grant never activated is refused", "core 6.4 step 2",
		inv(now, buy(OP1, now), buyOp("KTX", 1, 48000), denied("unknown_grant")))
	add("051-holder-mismatch", "Another key cannot use the grant", "core 6.4 step 3",
		ok(now, g),
		inv(now, invocation(agent2, g, OP1, "rail.search", searchArgs(), now, nil), searchOp(), denied("holder_mismatch")))
	forged := func() string {
		a := strings.Split(buy(OP1, now), ".")
		b := strings.Split(invocation(agent, g, OP1, "rail.purchase", m{"offer_id": "of_other", "seats": int64(1)}, now, nil), ".")
		return a[0] + "." + b[1] + "." + a[2]
	}()
	add("052-invocation-tampered", "An invocation changed after signing is refused", "core 6.4 step 3",
		ok(now, g), inv(now, forged, buyOp("KTX", 1, 48000), denied("bad_signature")))
	add("053-invocation-wrong-audience", "An invocation addressed to another enforcer is refused", "core 6.4 step 4",
		ok(now, g),
		inv(now, invocation(agent, g, OP1, "rail.search", searchArgs(), now, func(x m) { x["aud"] = "https://other.example" }),
			searchOp(), denied("wrong_audience")))
	add("054-stale", "An invocation older than max_skew is refused", "core 6.4 step 4",
		ok(now, g), inv(now+61, search(OP1, now), searchOp(), denied("stale")))
	add("055-skew-boundary", "An invocation exactly max_skew old is accepted", "core 6.4 step 4",
		ok(now, g), inv(now+60, search(OP1, now), searchOp(), allow("search")))
	chanBad := inv(now, search(OP1, now), searchOp(), denied("channel_mismatch"))
	chanBad.ChannelOK = boolp(false)
	add("056-channel-mismatch", "A message that differs from what was signed is refused", "core 6.4 step 4",
		ok(now, g), chanBad)
	add("057-expired", "A grant stops working at exactly exp", "core 6.4 step 5",
		ok(now, g), inv(t0+28800, search(OP1, t0+28800), searchOp(), denied("expired")))
	gLater := grant(G1, func(x m) { x["nbf"] = t0 + 3600 })
	add("058-not-yet-valid", "A grant does not work before nbf", "core 6.4 step 5",
		ok(now, gLater),
		inv(now, invocation(agent, gLater, OP1, "rail.search", searchArgs(), now, nil), searchOp(), denied("not_yet_valid")))
	add("059-unenrolled-after-activation", "Removing the enrollment stops every grant of that key", "core 2.1, 6.4 step 5",
		ok(now, g), step{Kind: "unenroll", Now: now + 1, Iss: tp(owner)},
		inv(now+2, search(OP1, now+2), searchOp(), denied("unknown_issuer")))

	// ---------- step 6
	add("060-retry-returns-recorded-result", "A repeated operation id returns the first result and does not run again", "core 6.4 step 6",
		ok(now, g),
		inv(now, buy(OP1, now), buyOp("KTX", 1, 48000), allow("buy")),
		inv(now+5, buy(OP1, now+5), buyOp("KTX", 1, 48000), expect{Decision: "allow", Reason: "ok", Status: "done", Replayed: true}))
	add("061-op-id-conflict", "The same operation id with other arguments is refused", "core 6.4 step 6",
		ok(now, g),
		inv(now, search(OP1, now), searchOp(), allow("search")),
		inv(now+1, invocation(agent, g, OP1, "rail.search", m{"from": "SEOUL", "to": "DAEGU", "date": "2026-12-19"}, now+1, nil),
			searchOp(), denied("op_conflict")))
	add("062-in-progress", "A retry while the first attempt is still reserved is refused and does not run", "core 6.4 step 6",
		ok(now, g),
		inv(now, buy(OP1, now), buyOp("KTX", 1, 48000), expect{Decision: "allow", Reason: "ok", Status: "reserved", Selected: "buy"}),
		inv(now+1, buy(OP1, now+1), buyOp("KTX", 1, 48000), denied("in_progress")))
	add("063-denied-request-can-be-sent-again", "A denial reserves nothing, so the same operation id may succeed later", "core 6.4",
		ok(now, g),
		inv(now, buy(OP1, now), buyOp("KTX", 1, 51000), denied("constraint_failed")),
		inv(now+1, buy(OP1, now+1), buyOp("KTX", 1, 48000), allow("buy")))

	// ---------- steps 7 and 8
	add("070-no-permission-for-action", "An action the grant does not list is refused", "core 6.4 step 7",
		ok(now, grant(G1, func(x m) {
			x["permissions"] = []any{perm("search", "rail:tickets", []string{"rail.search"}, nil)}
			delete(x, "allowances")
		})),
		func() step {
			gg := vectorsLastGrant()
			return inv(now, invocation(agent, gg, OP1, "rail.purchase", buyArgs(), now, nil), buyOp("KTX", 1, 48000), denied("no_permission"))
		}())
	rr := inv(now, buy(OP1, now), nil, denied("no_permission"))
	rr.ResolveReason = "no_permission"
	add("071-unresolvable-reference", "An offer the enforcer cannot resolve is refused", "core 5.1",
		ok(now, g), rr)
	add("072-resource-differs", "The invocation must name the resource the profile derives", "core 5.1, 6.4 step 7",
		ok(now, g),
		inv(now, invocation(agent, g, OP1, "rail.search", searchArgs(), now, func(x m) { x["resource"] = "rail:other" }),
			searchOp(), denied("no_permission")))
	add("073-two-seats", "Two seats fail the seat limit", "core 4.3",
		ok(now, g), inv(now, buy(OP1, now), buyOp("KTX", 2, 48000), denied("constraint_failed")))
	add("074-price-over-limit", "50,000 won fails a limit of 49,999", "core 4.3",
		ok(now, g), inv(now, buy(OP1, now), buyOp("KTX", 1, 50000), denied("constraint_failed")))
	add("075-wrong-train", "A train type outside the list is refused", "core 4.3",
		ok(now, g), inv(now, buy(OP1, now), buyOp("SRT", 1, 30000), denied("constraint_failed")))
	gUnknownFact := grant(G1, func(x m) {
		c := buyConstraints()
		c["carriage_class"] = test("eq", "first")
		x["permissions"].([]any)[1].(m)["constraints"] = c
	})
	add("076-unknown-fact", "A constraint on a fact the profile does not define never passes", "core 4.3",
		ok(now, gUnknownFact),
		inv(now, invocation(agent, gUnknownFact, OP1, "rail.purchase", buyArgs(), now, nil), buyOp("KTX", 1, 48000), denied("unsupported_constraint")))
	gUnknownOp := grant(G1, func(x m) {
		c := buyConstraints()
		c["total_krw"] = test("roughly", int64(49999))
		x["permissions"].([]any)[1].(m)["constraints"] = c
	})
	add("077-unknown-operator", "An unknown operator is not skipped", "core 4.3",
		ok(now, gUnknownOp),
		inv(now, invocation(agent, gUnknownOp, OP1, "rail.purchase", buyArgs(), now, nil), buyOp("KTX", 1, 48000), denied("unsupported_constraint")))
	gWrongType := grant(G1, func(x m) {
		c := buyConstraints()
		c["seats"] = test("max", "1")
		x["permissions"].([]any)[1].(m)["constraints"] = c
	})
	add("078-operand-type", "A limit written as a string is unsupported, not coerced", "core 4.3",
		ok(now, gWrongType),
		inv(now, invocation(agent, gWrongType, OP1, "rail.purchase", buyArgs(), now, nil), buyOp("KTX", 1, 48000), denied("unsupported_constraint")))
	gTwo := grant(G1, func(x m) {
		x["permissions"] = []any{
			perm("cheap", "rail:tickets", []string{"rail.purchase"}, m{
				"constraints": m{"total_krw": test("max", int64(20000))}, "allowances": []any{"tickets", "spend"}}),
			perm("ktx", "rail:tickets", []string{"rail.purchase"}, m{
				"constraints": m{"train_type": test("in", []any{"KTX"}), "total_krw": test("max", int64(49999))},
				"allowances":  []any{"tickets", "spend"}}),
		}
	})
	add("079-first-passing-permission", "The first permission whose tests all pass is selected", "core 6.4 step 8",
		ok(now, gTwo),
		inv(now, invocation(agent, gTwo, OP1, "rail.purchase", buyArgs(), now, nil), buyOp("KTX", 1, 48000), allow("ktx")))
	gSplit := grant(G1, func(x m) {
		x["permissions"] = []any{
			perm("cheap_any", "rail:tickets", []string{"rail.purchase"}, m{
				"constraints": m{"total_krw": test("max", int64(20000))}, "allowances": []any{"tickets", "spend"}}),
			perm("ktx_one", "rail:tickets", []string{"rail.purchase"}, m{
				"constraints": m{"train_type": test("in", []any{"KTX"}), "seats": test("max", int64(1))},
				"allowances":  []any{"tickets", "spend"}}),
		}
	})
	add("080-permissions-are-not-combined", "An operation that needs one test from each of two permissions is refused", "core 6.4 step 8",
		ok(now, gSplit),
		inv(now, invocation(agent, gSplit, OP1, "rail.purchase", buyArgs(), now, nil), buyOp("SRT", 1, 15000), allow("cheap_any")),
		inv(now, invocation(agent, gSplit, OP2, "rail.purchase", buyArgs(), now, nil), buyOp("SRT", 1, 30000), denied("constraint_failed")))
	gMixed := grant(G1, func(x m) {
		x["permissions"] = []any{
			perm("odd", "rail:tickets", []string{"rail.purchase"}, m{
				"constraints": m{"total_krw": test("roughly", int64(1))}, "allowances": []any{"tickets", "spend"}}),
			perm("ktx", "rail:tickets", []string{"rail.purchase"}, m{
				"constraints": m{"train_type": test("in", []any{"KTX"})}, "allowances": []any{"tickets", "spend"}}),
		}
	})
	add("081-mixed-unsupported", "With one unsupported and one failing permission the reason is constraint_failed", "core 6.4 step 8",
		ok(now, gMixed),
		inv(now, invocation(agent, gMixed, OP1, "rail.purchase", buyArgs(), now, nil), buyOp("SRT", 1, 30000), denied("constraint_failed")))
	add("082-unsupported-does-not-block-later", "An unsupported test disables only its own permission", "core 6.4 step 8",
		ok(now, gMixed),
		inv(now, invocation(agent, gMixed, OP1, "rail.purchase", buyArgs(), now, nil), buyOp("KTX", 1, 30000), allow("ktx")))

	// ---------- step 10: allowances, standing authority, approvals
	add("090-second-purchase-exceeds-count", "A second purchase exceeds a count of one", "core 6.4 step 10a",
		ok(now, g),
		inv(now, buy(OP1, now), buyOp("KTX", 1, 20000), allow("buy")),
		inv(now+1, buy(OP2, now+1), buyOp("KTX", 1, 20000), denied("allowance_exceeded")))
	gBudget := grant(G1, func(x m) {
		x["allowances"] = []any{
			m{"id": "tickets", "unit": "count", "limit": int64(5)},
			m{"id": "spend", "unit": "krw", "limit": int64(60000), "per_op": int64(49999)},
		}
	})
	bbuy := func(opID string, at int64) string {
		return invocation(agent, gBudget, opID, "rail.purchase", buyArgs(), at, nil)
	}
	add("091-money-budget-across-operations", "The money allowance is a running total", "core 4.4, 6.4 step 10a",
		ok(now, gBudget),
		inv(now, bbuy(OP1, now), buyOp("KTX", 1, 40000), allow("buy")),
		inv(now+1, bbuy(OP2, now+1), buyOp("KTX", 1, 30000), denied("allowance_exceeded")),
		inv(now+2, bbuy(OP3, now+2), buyOp("KTX", 1, 20000), allow("buy")))
	gPerOp := grant(G1, func(x m) {
		x["permissions"].([]any)[1].(m)["constraints"] = m{"train_type": test("in", []any{"KTX"})}
		x["allowances"] = []any{
			m{"id": "tickets", "unit": "count", "limit": int64(5)},
			m{"id": "spend", "unit": "krw", "limit": int64(100000), "per_op": int64(30000)},
		}
	})
	add("092-per-operation-ceiling", "per_op caps one operation even when the total has room", "core 4.4",
		ok(now, gPerOp),
		inv(now, invocation(agent, gPerOp, OP1, "rail.purchase", buyArgs(), now, nil), buyOp("KTX", 1, 30001), denied("allowance_exceeded")))
	failed := inv(now, bbuy(OP1, now), buyOp("KTX", 1, 40000), expect{Decision: "allow", Reason: "ok", Status: "failed", Selected: "buy"})
	failed.Refund = true
	add("093-failed-operation-refund", "A failed purchase returns its charges when the profile says so", "core 6.4 step 12",
		ok(now, gBudget), failed,
		inv(now+1, bbuy(OP2, now+1), buyOp("KTX", 1, 49999), allow("buy")))
	add("094-unknown-outcome-keeps-charges", "An unknown outcome keeps its charges and is never retried", "core 6.4 step 12",
		ok(now, g),
		inv(now, buy(OP1, now), buyOp("KTX", 1, 48000), expect{Decision: "allow", Reason: "ok", Status: "unknown", Selected: "buy"}),
		inv(now+1, buy(OP1, now+1), buyOp("KTX", 1, 48000), expect{Decision: "allow", Reason: "ok", Status: "unknown", Replayed: true}),
		inv(now+2, buy(OP2, now+2), buyOp("KTX", 1, 1000), denied("allowance_exceeded")))

	// A grant with no standing authority for spending: no per_op on the money allowance.
	gNoPerOp := grant(G1, func(x m) {
		x["allowances"] = []any{
			m{"id": "tickets", "unit": "count", "limit": int64(1)},
			m{"id": "spend", "unit": "krw", "limit": int64(49999)},
		}
	})
	nbuy := func(opID string, at int64, mut func(m)) string {
		return invocation(agent, gNoPerOp, opID, "rail.purchase", buyArgs(), at, mut)
	}
	op48 := buyOp("KTX", 1, 48000)
	oh := opHash(gNoPerOp, OP1, "rail.purchase", buyArgs())
	withAp := func(ap string, at int64) (string, string) {
		return nbuy(OP1, at, func(x m) { x["approval"] = hash(ap) }), ap
	}
	apStep := func(at int64, in, ap string, op *operation, e expect) step {
		s := inv(at, in, op, e)
		s.Approval = ap
		return s
	}
	add("100-spend-without-per-op-needs-approval", "A money allowance without per_op is not standing authority to spend", "core 5.3",
		ok(now, gNoPerOp),
		inv(now, nbuy(OP1, now, nil), op48, expect{Decision: "approval_required", Reason: "approval_required", Status: "none"}))
	gNoCount := grant(G1, func(x m) {
		x["permissions"].([]any)[1].(m)["allowances"] = []any{"spend"}
	})
	add("101-irreversible-without-count-needs-approval", "An irreversible action needs a count allowance or an approval", "core 5.3",
		ok(now, gNoCount),
		inv(now, invocation(agent, gNoCount, OP1, "rail.purchase", buyArgs(), now, nil), op48,
			expect{Decision: "approval_required", Reason: "approval_required", Status: "none"}))
	{
		in, ap := withAp(approval(owner, gNoPerOp, oh, op48, now+10, AP1, nil), now+10)
		add("102-approved-operation", "The owner's approval of the exact operation lets it run", "core 6.2, 6.4 step 10",
			ok(now, gNoPerOp),
			inv(now, nbuy(OP1, now, nil), op48, expect{Decision: "approval_required", Reason: "approval_required", Status: "none"}),
			apStep(now+10, in, ap, op48, allow("buy")))
	}
	{
		in, ap := withAp(approval(owner, gNoPerOp, oh, op48, now, AP1, nil), now)
		add("103-terms-changed-after-approval", "If the price moved after the owner approved, the approval does not match", "core 6.2",
			ok(now, gNoPerOp), apStep(now, in, ap, buyOp("KTX", 1, 49000), denied("approval_invalid")))
	}
	{
		other := opHash(gNoPerOp, OP2, "rail.purchase", buyArgs())
		ap := approval(owner, gNoPerOp, other, op48, now, AP1, nil)
		in := nbuy(OP1, now, func(x m) { x["approval"] = hash(ap) })
		add("104-approval-for-another-operation", "An approval of one operation cannot be attached to another", "core 6.2",
			ok(now, gNoPerOp), apStep(now, in, ap, op48, denied("approval_invalid")))
	}
	{
		ap := approval(stranger, gNoPerOp, oh, op48, now, AP1, nil)
		in := nbuy(OP1, now, func(x m) { x["approval"] = hash(ap) })
		add("105-approval-by-another-key", "Only the key that issued the grant can approve", "core 6.2",
			ok(now, gNoPerOp), apStep(now, in, ap, op48, denied("approval_invalid")))
	}
	{
		ap := approval(agent, gNoPerOp, oh, op48, now, AP1, func(x m) { x["iss"] = tp(owner) })
		in := nbuy(OP1, now, func(x m) { x["approval"] = hash(ap) })
		add("106-agent-signs-its-own-approval", "An agent cannot approve its own operation", "core 6.2",
			ok(now, gNoPerOp), apStep(now, in, ap, op48, denied("approval_invalid")))
	}
	{
		in, ap := withAp(approval(owner, gNoPerOp, oh, op48, now, AP1, nil), now+301)
		add("107-approval-expired", "An approval is refused at exactly its exp", "core 6.2",
			ok(now, gNoPerOp), apStep(now+300, nbuy(OP1, now+300, func(x m) { x["approval"] = hash(ap) }), ap, op48, denied("approval_invalid")))
		_ = in
	}
	{
		// One approval, used once for OP1, then presented again for a second operation id.
		ap := approval(owner, gNoPerOp, oh, op48, now, AP1, nil)
		in1 := nbuy(OP1, now, func(x m) { x["approval"] = hash(ap) })
		gBig := grant(G1, func(x m) {
			x["allowances"] = []any{
				m{"id": "tickets", "unit": "count", "limit": int64(3)},
				m{"id": "spend", "unit": "krw", "limit": int64(149997)},
			}
		})
		ohBig1 := opHash(gBig, OP1, "rail.purchase", buyArgs())
		apBig := approval(owner, gBig, ohBig1, op48, now, AP1, nil)
		big1 := invocation(agent, gBig, OP1, "rail.purchase", buyArgs(), now, func(x m) { x["approval"] = hash(apBig) })
		ohBig2 := opHash(gBig, OP2, "rail.purchase", buyArgs())
		apBig2 := approval(owner, gBig, ohBig2, op48, now+1, AP1, nil) // same approval jti, new operation
		big2 := invocation(agent, gBig, OP2, "rail.purchase", buyArgs(), now+1, func(x m) { x["approval"] = hash(apBig2) })
		add("108-approval-id-used-once", "An approval id is used at most once", "core 6.2",
			ok(now, gBig), apStep(now, big1, apBig, op48, allow("buy")), apStep(now+1, big2, apBig2, op48, denied("approval_invalid")))
		_, _ = in1, ap
	}
	{
		// Approval cannot make a constraint pass.
		op := buyOp("KTX", 2, 48000)
		args := m{"offer_id": "of_81c2", "seats": int64(2)}
		oh2 := opHash(gNoPerOp, OP1, "rail.purchase", args)
		ap := approval(owner, gNoPerOp, oh2, op, now, AP1, nil)
		in := invocation(agent, gNoPerOp, OP1, "rail.purchase", args, now, func(x m) { x["approval"] = hash(ap) })
		add("109-approval-cannot-bypass-constraint", "An approval satisfies section 5.3 and nothing else", "core 6.2",
			ok(now, gNoPerOp), apStep(now, in, ap, op, denied("constraint_failed")))
	}
	{
		// Approval cannot lift an allowance.
		gSmall := grant(G1, func(x m) {
			x["permissions"].([]any)[1].(m)["constraints"] = m{"train_type": test("in", []any{"KTX"})}
			x["allowances"] = []any{
				m{"id": "tickets", "unit": "count", "limit": int64(1)},
				m{"id": "spend", "unit": "krw", "limit": int64(10000)},
			}
		})
		ohs := opHash(gSmall, OP1, "rail.purchase", buyArgs())
		ap := approval(owner, gSmall, ohs, op48, now, AP1, nil)
		in := invocation(agent, gSmall, OP1, "rail.purchase", buyArgs(), now, func(x m) { x["approval"] = hash(ap) })
		add("110-approval-cannot-lift-allowance", "An approved operation is still charged and still limited", "core 6.2, 6.4 step 10a",
			ok(now, gSmall), apStep(now, in, ap, op48, denied("allowance_exceeded")))
	}
	{
		ap := approval(owner, gNoPerOp, oh, op48, now, AP1, nil)
		add("111-approval-not-referenced", "An approval the invocation does not name makes the request malformed", "core 6.4 step 1",
			ok(now, gNoPerOp), apStep(now, nbuy(OP1, now, nil), ap, op48, denied("malformed")))
	}
	{
		// A valid-looking but wrong approval is checked even when standing authority would do.
		ohg := opHash(g, OP1, "rail.purchase", buyArgs())
		ap := approval(stranger, g, ohg, op48, now, AP1, nil)
		in := invocation(agent, g, OP1, "rail.purchase", buyArgs(), now, func(x m) { x["approval"] = hash(ap) })
		add("112-bad-approval-is-never-ignored", "A presented approval is verified even when it is not needed", "core 6.4 step 10b",
			ok(now, g), apStep(now, in, ap, op48, denied("approval_invalid")))
	}
	discl := &operation{Resource: "rail:tickets", Facts: m{"destination": "mail:someone@example.com"},
		Effects: []string{"disclose"}, Charges: map[string]int64{"count": 1}}
	add("113-disclose-always-needs-approval", "No grant carries standing authority to disclose in 0.1", "core 5.3",
		ok(now, g), inv(now, search(OP1, now), discl, expect{Decision: "approval_required", Reason: "approval_required", Status: "none"}))

	// ---------- revocation and replacement
	add("120-revoked-grant", "After a revocation the next invocation is refused", "core 7.1",
		ok(now, g), inv(now, search(OP1, now), searchOp(), allow("search")),
		step{Kind: "revoke", Now: now + 1, Revocation: revocation(owner, now+1, G1, false), Expect: &expect{Decision: "allow", Reason: "ok"}},
		inv(now+2, search(OP2, now+2), searchOp(), denied("revoked")))
	add("121-forged-revocation", "A revocation signed by another key has no effect", "core 7.1",
		ok(now, g),
		step{Kind: "revoke", Now: now + 1, Revocation: sign(stranger, core.TypRevocation, m{"ver": "0.1", "iat": now + 1, "iss": tp(owner), "aud": aud, "jti": G1}),
			Expect: &expect{Decision: "deny", Reason: "unknown_issuer"}},
		inv(now+2, search(OP1, now+2), searchOp(), allow("search")))
	add("122-revoke-all", "Revoke-all stops every grant issued up to that time", "core 7.1",
		ok(now, g),
		step{Kind: "revoke", Now: now + 1, Revocation: revocation(owner, now+1, "", true), Expect: &expect{Decision: "allow", Reason: "ok"}},
		inv(now+2, search(OP1, now+2), searchOp(), denied("revoked")),
		act(now+3, grant(G2, nil), "deny", "revoked"),
		ok(now+4, grant(G3, func(x m) { x["iat"] = now + 2; x["nbf"] = now + 2 })))
	add("123-old-revoke-all-replayed", "Replaying an older revoke-all does not lower the mark", "core 7.1",
		step{Kind: "revoke", Now: now + 10, Revocation: revocation(owner, now+10, "", true), Expect: &expect{Decision: "allow", Reason: "ok"}},
		step{Kind: "revoke", Now: now + 11, Revocation: revocation(owner, now-50, "", true), Expect: &expect{Decision: "allow", Reason: "ok"}},
		act(now+12, grant(G1, func(x m) { x["iat"] = now + 5; x["nbf"] = now + 5 }), "deny", "revoked"))
	add("124-revoke-before-activation", "Revoking an id the enforcer has not seen blocks its later activation", "core 7.1",
		step{Kind: "revoke", Now: now, Revocation: revocation(owner, now, G1, false), Expect: &expect{Decision: "allow", Reason: "ok"}},
		act(now+1, g, "deny", "jti_conflict"))
	add("125-revocation-both-forms", "A revocation with both jti and all is malformed", "core 7.1",
		step{Kind: "revoke", Now: now, Revocation: sign(owner, core.TypRevocation, m{"ver": "0.1", "iat": now, "iss": tp(owner), "aud": aud, "jti": G1, "all": true}),
			Expect: &expect{Decision: "deny", Reason: "malformed"}})
	lr := int64(now + 1)
	add("126-local-control-path", "The restrict-only control path revokes without a signature", "core 7.1",
		ok(now, g), step{Kind: "revoke_local", Now: now + 1, Iss: tp(owner), AllAt: &lr},
		inv(now+2, search(OP1, now+2), searchOp(), denied("revoked")))

	gNarrow := grant(G2, func(x m) {
		x["replaces"] = []any{G1}
		x["permissions"] = []any{perm("search", "rail:tickets", []string{"rail.search"}, nil)}
		delete(x, "allowances")
	})
	add("130-replacement-retires-at-activation", "The old grant stops when the new one is activated, not when it is first used", "core 7.2",
		ok(now, g), ok(now+1, gNarrow),
		inv(now+2, buy(OP1, now+2), buyOp("KTX", 1, 48000), denied("replaced")),
		inv(now+2, invocation(agent, gNarrow, OP2, "rail.search", searchArgs(), now+2, nil), searchOp(), allow("search")))
	// Budget continuity: spend 40,000 under G1, then replace with a grant that keeps the same allowance ids.
	gCont := grant(G2, func(x m) {
		x["replaces"] = []any{G1}
		x["allowances"] = []any{
			m{"id": "tickets", "unit": "count", "limit": int64(5)},
			m{"id": "spend", "unit": "krw", "limit": int64(60000), "per_op": int64(49999)},
		}
	})
	add("131-replacement-keeps-consumption", "Editing a grant does not refill its budget", "core 7.3",
		ok(now, gBudget), inv(now, bbuy(OP1, now), buyOp("KTX", 1, 40000), allow("buy")),
		ok(now+1, gCont),
		inv(now+2, invocation(agent, gCont, OP2, "rail.purchase", buyArgs(), now+2, nil), buyOp("KTX", 1, 30000), denied("allowance_exceeded")),
		inv(now+3, invocation(agent, gCont, OP3, "rail.purchase", buyArgs(), now+3, nil), buyOp("KTX", 1, 20000), allow("buy")))
	gLower := grant(G2, func(x m) {
		x["replaces"] = []any{G1}
		x["allowances"] = []any{
			m{"id": "tickets", "unit": "count", "limit": int64(5)},
			m{"id": "spend", "unit": "krw", "limit": int64(30000), "per_op": int64(30000)},
		}
	})
	add("132-limit-lowered-below-consumed", "A limit below what was already consumed leaves nothing", "core 7.3",
		ok(now, gBudget), inv(now, bbuy(OP1, now), buyOp("KTX", 1, 40000), allow("buy")),
		ok(now+1, gLower),
		inv(now+2, invocation(agent, gLower, OP2, "rail.purchase", buyArgs(), now+2, nil), buyOp("KTX", 1, 1000), denied("allowance_exceeded")))
	gConflict := grant(G2, func(x m) {
		x["allowances"] = []any{
			m{"id": "tickets", "unit": "count", "limit": int64(1)},
			m{"id": "spend", "unit": "krw", "limit": int64(999999), "per_op": int64(999999)},
		}
	})
	add("133-second-grant-cannot-raise-shared-allowance", "A second live grant cannot redefine an allowance another live grant uses", "core 6.3 step 7",
		ok(now, g), act(now+1, gConflict, "deny", "allowance_conflict"))
	gUnit := grant(G2, func(x m) {
		x["replaces"] = []any{G1}
		x["allowances"] = []any{
			m{"id": "tickets", "unit": "count", "limit": int64(1)},
			m{"id": "spend", "unit": "usd", "limit": int64(49999), "per_op": int64(49999)},
		}
	})
	add("134-allowance-unit-is-fixed", "The unit of an allowance id never changes", "core 6.3 step 7",
		ok(now, g), act(now+1, gUnit, "deny", "allowance_conflict"))
	// Expired grant, same allowance id in a fresh grant: the count continues.
	gShort := grant(G1, func(x m) { x["exp"] = t0 + 200 })
	gAgain := grant(G2, func(x m) { x["iat"] = t0 + 300; x["nbf"] = t0 + 300; x["exp"] = t0 + 3600 })
	add("135-expiry-does-not-reset-allowance", "Reusing an allowance id after expiry continues the old count", "core 7.3",
		ok(now, gShort),
		inv(now, invocation(agent, gShort, OP1, "rail.purchase", buyArgs(), now, nil), buyOp("KTX", 1, 48000), allow("buy")),
		ok(t0+300, gAgain),
		inv(t0+301, invocation(agent, gAgain, OP2, "rail.purchase", buyArgs(), t0+301, nil), buyOp("KTX", 1, 1000), denied("allowance_exceeded")))

	// ---------- clock
	add("140-clock-went-backwards", "An enforcer whose clock moved back denies", "core 3.5",
		ok(now, g), inv(now-50, search(OP1, now-50), searchOp(), denied("state_unavailable")))

	// ---------- patterns
	fsGrant := func(res string) string {
		return grant(G1, func(x m) {
			x["permissions"] = []any{perm("files", res, []string{"fs.read"}, nil)}
			delete(x, "allowances")
		})
	}
	fsOp := func(path string) *operation {
		return &operation{Resource: "fs:" + path, Facts: m{"path": path, "ext": "md", "size": int64(0), "hidden": "no"},
			Effects: []string{"read"}, Charges: map[string]int64{"count": 1}}
	}
	fsInv := func(gj, opID, path string) string {
		return invocation(agent, gj, opID, "fs.read", m{"path": path}, now, func(x m) { x["resource"] = "fs:" + path })
	}
	gf := fsGrant("fs:/Users/me/notes/*")
	v := add("150-directory-pattern", "A directory pattern covers what is under it and not a sibling with the same prefix", "core 4.2",
		ok(now, gf),
		inv(now, fsInv(gf, OP1, "/Users/me/notes/a.md"), fsOp("/Users/me/notes/a.md"), allow("files")),
		inv(now, fsInv(gf, OP2, "/Users/me/notes-private/a.md"), fsOp("/Users/me/notes-private/a.md"), denied("no_permission")),
		inv(now, fsInv(gf, OP3, "/Users/me/notes"), fsOp("/Users/me/notes"), allow("files")))
	v.Enroll = m{tp(owner): m{"jwk": core.JWKMap(owner.Public()), "patterns": []any{"fs:/Users/me/*"}}}
	v = add("151-enrollment-must-cover-pattern", "An enrolled directory does not authorize granting its parent", "core 4.2",
		act(now, fsGrant("fs:/Users/*"), "deny", "issuer_not_authorized"))
	v.Enroll = m{tp(owner): m{"jwk": core.JWKMap(owner.Public()), "patterns": []any{"fs:/Users/me/*"}}}
	v = add("154-enrollment-is-containment-not-spelling", "With a directory literally named *, a grant spelled like the enrolled prefix is still refused", "core 4.2",
		act(now, fsGrant("fs:/d/*"), "deny", "issuer_not_authorized"),
		ok(now, fsGrant("fs:/d/*/sub/*")))
	v.Enroll = m{tp(owner): m{"jwk": core.JWKMap(owner.Public()), "patterns": []any{"fs:/d/*/*"}}}
	gPrefix := grant(G1, func(x m) {
		x["permissions"] = []any{perm("files", "fs:/Users/me/*", []string{"fs.read"}, m{
			"constraints": m{"path": test("prefix", "/Users/me/notes/"), "ext": test("in", []any{"md", "txt"})}})}
		delete(x, "allowances")
	})
	v = add("152-prefix-test", "The prefix test respects component boundaries", "core 4.3",
		ok(now, gPrefix),
		inv(now, fsInv(gPrefix, OP1, "/Users/me/notes/a.md"), fsOp("/Users/me/notes/a.md"), allow("files")),
		inv(now, fsInv(gPrefix, OP2, "/Users/me/notesx/a.md"), fsOp("/Users/me/notesx/a.md"), denied("constraint_failed")))
	v.Enroll = m{tp(owner): m{"jwk": core.JWKMap(owner.Public()), "patterns": []any{"fs:/Users/me/*"}}}
	gCal := grant(G1, func(x m) {
		x["permissions"] = []any{perm("cal", "calendar:*", []string{"calendar.read"}, m{
			"constraints": m{"days_from_today": test("between", []any{int64(0), int64(6)})}})}
		delete(x, "allowances")
	})
	calOp := func(days int64) *operation {
		return &operation{Resource: "calendar:Work", Facts: m{"calendar": "Work", "date": "2026-12-19", "days_from_today": days},
			Effects: []string{"read"}, Charges: map[string]int64{"count": 1}}
	}
	calInv := func(opID string) string {
		return invocation(agent, gCal, opID, "calendar.read", m{"calendar": "Work", "date": "2026-12-19"}, now, func(x m) { x["resource"] = "calendar:Work" })
	}
	v = add("153-profile-pattern-and-between", "A profile pattern covers its names; between is inclusive at both ends", "core 4.2, 4.3",
		ok(now, gCal),
		inv(now, calInv(OP1), calOp(6), allow("cal")),
		inv(now, calInv(OP2), calOp(7), denied("constraint_failed")))
	v.Enroll = m{tp(owner): m{"jwk": core.JWKMap(owner.Public()), "patterns": []any{"calendar:*"}}}

	// ---------- two issuers do not collide
	g2 := sign(owner2, core.TypGrant, func() m {
		x := baseGrant(G1)
		x["iss"] = tp(owner2)
		return x
	}())
	in2 := sign(agent, core.TypInvocation, m{"ver": "0.1", "iat": now, "iss": tp(owner2), "grant": hash(g2),
		"op_id": OP1, "aud": aud, "resource": "rail:tickets", "action": "rail.purchase", "args": buyArgs(), "channel": m{"kind": "test"}})
	v = add("160-two-issuers-same-ids", "Two owners with the same grant id, operation id and allowance ids do not affect each other", "core 8",
		ok(now, g), ok(now, g2),
		inv(now, buy(OP1, now), buyOp("KTX", 1, 48000), allow("buy")),
		inv(now, in2, buyOp("KTX", 1, 48000), allow("buy")))
	v.Enroll[tp(owner2)] = m{"jwk": core.JWKMap(owner2.Public()), "patterns": []any{"rail:tickets"}}

	// ---------- added after the independent implementation review
	highS := func(jws string) string {
		parts := strings.Split(jws, ".")
		sig, _ := base64.RawURLEncoding.DecodeString(parts[2])
		n := elliptic.P256().Params().N
		sv := new(big.Int).SetBytes(sig[32:])
		sv.Sub(n, sv)
		sv.FillBytes(sig[32:])
		return parts[0] + "." + parts[1] + "." + base64.RawURLEncoding.EncodeToString(sig)
	}
	add("170-signature-other-encoding", "The other valid encoding of the same signature is the same grant", "core 3.1, 3.4",
		ok(now, g), ok(now+1, highS(g)),
		inv(now+2, buy(OP1, now+2), buyOp("KTX", 1, 48000), allow("buy")))
	zeroSig := func() string {
		parts := strings.Split(g, ".")
		return parts[0] + "." + parts[1] + "." + base64.RawURLEncoding.EncodeToString(make([]byte, 64))
	}()
	add("171-signature-scalar-zero", "A signature with a zero scalar is malformed, not merely wrong", "core 3.1",
		act(now, zeroSig, "deny", "malformed"))
	offCurve := grant(G1, func(x m) {
		j := core.JWKMap(agent.Public())
		j["y"] = j["x"]
		x["sub_jwk"] = j
	})
	add("172-sub-jwk-off-curve", "An agent key that is not a point on the curve is malformed", "core 3.1",
		act(now, offCurve, "deny", "malformed"))
	intKeys := invocation(agent, g, OP1, "rail.search", m{"10": "a", "2": "b"}, now, nil)
	add("173-integer-like-member-names", "Members named 10 and 2 are ordered as bytes: 10 comes first", "core 3.2",
		ok(now, g), inv(now, intKeys, searchOp(), allow("search")))
	{
		good := func() string {
			b, _ := jose.Canonical(m{"ver": "0.1", "iat": now, "iss": tp(owner), "grant": hash(g), "op_id": OP1, "aud": aud,
				"resource": "rail:tickets", "action": "rail.search", "args": m{"10": "a", "2": "b"}, "channel": m{"kind": "test"}})
			return string(b)
		}()
		swapped := strings.Replace(good, `{"10":"a","2":"b"}`, `{"2":"b","10":"a"}`, 1)
		add("174-integer-like-names-numeric-order", "Numeric order of member names is not canonical", "core 3.2",
			ok(now, g), inv(now, rawJWS(agent, header(agent, core.TypInvocation), swapped), searchOp(), denied("malformed")))
		deep := m{"a": m{"b": m{"c": m{"d": m{"e": m{"f": m{"g": m{"h": "x"}}}}}}}}
		add("175-nesting-too-deep", "An object nested nine levels deep is rejected", "core 3.2",
			ok(now, g), inv(now, rawJWS(agent, header(agent, core.TypInvocation),
				strings.Replace(good, `{"10":"a","2":"b"}`, func() string { b, _ := json.Marshal(deep); return string(b) }(), 1)),
				searchOp(), denied("malformed")))
	}
	gNext := grant(G2, func(x m) { x["replaces"] = []any{G1} })
	gFork := grant(G3, func(x m) { x["replaces"] = []any{G1} })
	add("180-replacement-is-a-line", "A grant that was already replaced cannot be replaced again", "core 6.3 step 6",
		ok(now, g), ok(now+1, gNext), act(now+2, gFork, "deny", "unknown_replacement"))
	add("181-op-id-across-successor-grants", "The same operation id under the successor grant is a conflict, not a new operation", "core 6.4 step 6",
		ok(now, g), inv(now, search(OP1, now), searchOp(), allow("search")),
		ok(now+1, gNext),
		inv(now+2, invocation(agent, gNext, OP1, "rail.search", searchArgs(), now+2, nil), searchOp(), denied("op_conflict")))
	add("182-reactivate-after-revoke-all", "A grant covered by a revoke-all mark cannot be activated again", "core 6.3 step 5",
		ok(now, g),
		step{Kind: "revoke", Now: now + 1, Revocation: revocation(owner, now+1, "", true), Expect: &expect{Decision: "allow", Reason: "ok"}},
		act(now+2, g, "deny", "revoked"))
	add("183-re-enrollment-does-not-restore", "Enrolling the same key again does not bring back the grants it had", "core 2.1",
		ok(now, g),
		step{Kind: "unenroll", Now: now + 1, Iss: tp(owner)},
		step{Kind: "enroll", Now: now + 2, Iss: tp(owner)},
		inv(now+3, search(OP1, now+3), searchOp(), denied("revoked")),
		act(now+3, g, "deny", "revoked"),
		ok(now+4, grant(G2, func(x m) { x["iat"] = now + 2; x["nbf"] = now + 2 })))
	badCount := buyOp("KTX", 1, 48000)
	badCount.Charges = map[string]int64{"count": 2, "krw": 48000}
	add("184-count-charge-must-be-one", "A profile that reports a count charge other than 1 is refused", "core 5, 6.4 step 7",
		ok(now, g), inv(now, buy(OP1, now), badCount, denied("malformed")))
	noMoney := buyOp("KTX", 1, 48000)
	noMoney.Charges = map[string]int64{"count": 1}
	add("185-missing-charge-for-listed-allowance", "An operation that does not charge a unit its permission lists is refused", "core 5.2",
		ok(now, g), inv(now, buy(OP1, now), noMoney, denied("malformed")))
	add("186-clock-rollback-then-recover", "A revocation is refused while the clock is behind and accepted once it catches up", "core 3.5",
		ok(now, g),
		step{Kind: "revoke", Now: now - 10, Revocation: revocation(owner, now-10, G1, false), Expect: &expect{Decision: "deny", Reason: "state_unavailable"}},
		inv(now+1, search(OP1, now+1), searchOp(), allow("search")),
		step{Kind: "revoke", Now: now + 2, Revocation: revocation(owner, now-10, G1, false), Expect: &expect{Decision: "allow", Reason: "ok"}},
		inv(now+3, search(OP2, now+3), searchOp(), denied("revoked")))
	{
		ap := approval(owner, gNoPerOp, oh, op48, now+10, AP1, nil)
		in := nbuy(OP1, now+10, func(x m) { x["approval"] = hash(ap) })
		in2 := nbuy(OP1, now+20, func(x m) { x["approval"] = hash(ap) })
		replay := apStep(now+20, in2, ap, op48, expect{Decision: "allow", Reason: "ok", Status: "done", Replayed: true})
		add("187-challenge-approve-replay", "A challenged operation runs once after approval; sending it again returns the same result", "core 6.2, 6.4",
			ok(now, gNoPerOp),
			inv(now, nbuy(OP1, now, nil), op48, expect{Decision: "approval_required", Reason: "approval_required", Status: "none"}),
			apStep(now+10, in, ap, op48, allow("buy")), replay)
	}
	add("188-same-op-id-different-agents", "Two agents of one owner may use the same operation id", "core 6.4 step 6",
		ok(now, g),
		ok(now, sign(owner, core.TypGrant, func() m {
			x := baseGrant(G2)
			x["sub"] = tp(agent2)
			x["sub_jwk"] = core.JWKMap(agent2.Public())
			x["permissions"] = []any{perm("search", "rail:tickets", []string{"rail.search"}, nil)}
			delete(x, "allowances")
			return x
		}())),
		inv(now, search(OP1, now), searchOp(), allow("search")),
		func() step {
			g2b := vectors2ndGrant
			return inv(now, sign(agent2, core.TypInvocation, m{"ver": "0.1", "iat": now, "iss": tp(owner), "grant": hash(g2b),
				"op_id": OP1, "aud": aud, "resource": "rail:tickets", "action": "rail.search", "args": searchArgs(), "channel": m{"kind": "test"}}),
				searchOp(), allow("search"))
		}())
}

// vectors2ndGrant is patched in main for vector 188, whose invocation must
// name a grant created inline.
var vectors2ndGrant string

// vectorsLastGrant returns the grant of the first step of the vector being
// built. It exists so a vector can refer to a grant created inline.
var lastInline string

func vectorsLastGrant() string { return lastInline }

func main() {
	// 070 needs its inline grant before the invocation that refers to it.
	lastInline = grant(G1, func(x m) {
		x["permissions"] = []any{perm("search", "rail:tickets", []string{"rail.search"}, nil)}
		delete(x, "allowances")
	})
	vectors2ndGrant = sign(owner, core.TypGrant, func() m {
		x := baseGrant(G2)
		x["sub"] = tp(agent2)
		x["sub_jwk"] = core.JWKMap(agent2.Public())
		x["permissions"] = []any{perm("search", "rail:tickets", []string{"rail.search"}, nil)}
		delete(x, "allowances")
		return x
	}())
	build()
	for i := range vectors {
		if vectors[i].ID == "188-same-op-id-different-agents" {
			vectors[i].Steps[1].Grant = vectors2ndGrant
		}
		if vectors[i].ID == "070-no-permission-for-action" {
			vectors[i].Steps[0].Grant = lastInline
		}
	}
	dir := "conformance/vectors"
	if len(os.Args) > 1 {
		dir = os.Args[1]
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		panic(err)
	}
	old, _ := filepath.Glob(filepath.Join(dir, "*.json"))
	for _, f := range old {
		os.Remove(f)
	}
	for _, v := range vectors {
		b, err := json.MarshalIndent(v, "", "  ")
		if err != nil {
			panic(err)
		}
		if err := os.WriteFile(filepath.Join(dir, v.ID+".json"), append(b, '\n'), 0o644); err != nil {
			panic(err)
		}
	}
	fmt.Printf("wrote %d vectors to %s\n", len(vectors), dir)
}
