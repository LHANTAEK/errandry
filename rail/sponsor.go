package rail

import (
	"crypto/ecdsa"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"sync"

	"github.com/LHANTAEK/errandry/core"
	"github.com/LHANTAEK/errandry/internal/jose"
)

// This file is the experimental sponsor profile (spec/v0.1/sponsor-profile.md):
// a test sponsor, the site's guest desk, and incident requests. Identities
// are synthetic.

const (
	TypSponsorship = "errandry-sponsorship+jws"
	TypIncident    = "errandry-incident+jws"
)

func rid(prefix string) string {
	b := make([]byte, 16)
	rand.Read(b)
	return prefix + base64.RawURLEncoding.EncodeToString(b)
}

// Sponsor is a test sponsor: a party that knows people and will say, under a
// published policy, that a person stands behind an agent.
type Sponsor struct {
	ID     string // for example https://sponsor.example
	Policy string

	mu       sync.Mutex
	key      *jose.SoftKey
	secret   []byte
	refs     map[string]sponsored // incident_ref -> who
	seen     map[string]bool      // incident request ids
	Received int
	Refused  int
	Resolved int
	Log      []string
}

type sponsored struct{ person, aud, cnf string }

// NewSponsor creates a test sponsor.
func NewSponsor(id string) *Sponsor {
	k, _ := jose.NewSoftKey()
	secret := make([]byte, 32)
	rand.Read(secret)
	return &Sponsor{ID: id, Policy: id + "/policy/2026-12", key: k, secret: secret,
		refs: map[string]sponsored{}, seen: map[string]bool{}}
}

// Key returns the sponsor's public key.
func (sp *Sponsor) Key() *ecdsa.PublicKey { return sp.key.Public() }

// Assert issues a sponsorship assertion for person acting at audience aud
// with the agent key cnf. The pseudonym is stable for this person at this
// audience and different at every other audience.
func (sp *Sponsor) Assert(person, aud, cnf string, now int64) (string, error) {
	sp.mu.Lock()
	defer sp.mu.Unlock()
	mac := hmac.New(sha256.New, sp.secret)
	mac.Write([]byte(person + "\x00" + aud))
	sub := "p_" + base64.RawURLEncoding.EncodeToString(mac.Sum(nil))[:24]
	ref := rid("ir_")
	sp.refs[ref] = sponsored{person, aud, cnf}
	return jose.Sign(sp.key, TypSponsorship, map[string]any{
		"ver": core.Version, "iat": now, "jti": rid("sp_"), "iss": sp.ID, "aud": aud, "sub": sub, "cnf": cnf,
		"claims": []any{"human_backed", "incident_resolvable"}, "policy": sp.Policy,
		"incident_ref": ref, "exp": now + 3600,
	})
}

type assertion struct {
	ref, iss, aud, sub, cnf, policy, incidentRef string
	iat, exp                                     int64
	claims                                       map[string]bool
	parsed                                       *jose.Parsed
}

func parseAssertion(jws string) (*assertion, error) {
	p, err := jose.Parse(jws, TypSponsorship)
	if err != nil {
		return nil, err
	}
	m := p.Payload
	str := func(k string) string { s, _ := m[k].(string); return s }
	num := func(k string) int64 { n, _ := m[k].(int64); return n }
	a := &assertion{ref: p.Ref(), iss: str("iss"), aud: str("aud"), sub: str("sub"), cnf: str("cnf"),
		policy: str("policy"), incidentRef: str("incident_ref"), iat: num("iat"), exp: num("exp"),
		claims: map[string]bool{}, parsed: p}
	list, _ := m["claims"].([]any)
	for _, c := range list {
		if s, ok := c.(string); ok {
			a.claims[s] = true
		}
	}
	if len(m) != 11 || str("ver") != core.Version || str("jti") == "" || a.iss == "" || a.aud == "" || a.sub == "" ||
		a.cnf == "" || a.policy == "" || a.incidentRef == "" || !(a.iat < a.exp) || a.exp-a.iat > 86400 {
		return nil, errors.New("bad assertion")
	}
	return a, nil
}

// ---- the site's guest desk

type sponsorEntry struct {
	key    *ecdsa.PublicKey
	policy string
}

type guestDesk struct {
	issuer   *jose.SoftKey // the site's own key for guest grants
	sponsors map[string]sponsorEntry
}

// AcceptSponsor configures the site to accept a sponsor (id, key, policy).
func (s *Site) AcceptSponsor(id string, key *ecdsa.PublicKey, policy string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.guest == nil {
		k, _ := jose.NewSoftKey()
		s.guest = &guestDesk{issuer: k, sponsors: map[string]sponsorEntry{}}
		iss := jose.Thumbprint(k.Public())
		s.state.Enroll[iss] = core.Enrolled{JWK: core.JWKMap(k.Public()), Patterns: []string{"rail:tickets"}}
	}
	s.guest.sponsors[id] = sponsorEntry{key, policy}
}

func (s *Site) sponsorList() []map[string]any {
	out := []map[string]any{}
	if s.guest == nil {
		return out
	}
	for id, e := range s.guest.sponsors {
		out = append(out, map[string]any{"iss": id, "jwk": core.JWKMap(e.key), "policy": e.policy})
	}
	return out
}

// verifyAssertion is step 9 for the sponsor kind (sponsor-profile 4).
func (s *Site) verifyAssertion(jws, agentKid string, now int64) (*assertion, bool) {
	if s.guest == nil {
		return nil, false
	}
	a, err := parseAssertion(jws)
	if err != nil {
		return nil, false
	}
	e, ok := s.guest.sponsors[a.iss]
	if !ok || a.parsed.Verify(e.key) != nil || a.aud != s.Origin || a.cnf != agentKid ||
		!(a.iat <= now && now < a.exp) || a.policy != e.policy ||
		!a.claims["human_backed"] || !a.claims["incident_resolvable"] {
		return nil, false
	}
	return a, true
}

func (s *Site) checkEvidence(now int64) func(*core.Invocation, *core.Grant, []string) string {
	return func(in *core.Invocation, g *core.Grant, evidence []string) string {
		if len(evidence) == 0 {
			return core.REvidenceMissing
		}
		if len(evidence) != 1 {
			return core.REvidenceInvalid
		}
		if _, ok := s.verifyAssertion(evidence[0], in.Kid, now); !ok {
			return core.REvidenceInvalid
		}
		return ""
	}
}

// guestAccount names the account of a guest grant: the sponsor and the
// pairwise pseudonym, never the agent key.
func (s *Site) guestAccount(g *core.Grant, evidence []string) (string, bool) {
	if s.guest == nil || g.Iss != jose.Thumbprint(s.guest.issuer.Public()) {
		return "", false
	}
	// A guest grant without a usable assertion still resolves, to an account
	// that owns nothing, so that step 9 reports the missing evidence.
	if len(evidence) != 1 {
		return "guest:none", true
	}
	a, err := parseAssertion(evidence[0])
	if err != nil {
		return "guest:none", true
	}
	return "guest:" + a.iss + ":" + a.sub, true
}

// handleGuest admits a sponsored agent with no account: it checks the
// assertion and issues the site's own guest grant. The sponsor grants
// nothing; the site's guest policy does.
func (s *Site) handleGuest(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Sponsorship string         `json:"sponsorship"`
		AgentJWK    map[string]any `json:"agent_jwk"`
	}
	if json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&body) != nil {
		http.Error(w, "bad body", 400)
		return
	}
	jb, _ := json.Marshal(body.AgentJWK)
	var j jose.PublicJWK
	json.Unmarshal(jb, &j)
	agent, err := jose.FromJWK(j)
	if err != nil {
		http.Error(w, "bad key", 400)
		return
	}
	now := s.Now().Unix()
	s.mu.Lock()
	defer s.mu.Unlock()
	a, ok := s.verifyAssertion(body.Sponsorship, jose.Thumbprint(agent), now)
	if !ok {
		problem(w, core.Result{Decision: core.Deny, Reason: core.REvidenceInvalid})
		return
	}
	// Limits are keyed on the sponsor and the pseudonym. A new agent key for
	// the same person draws from the same counter.
	h := sha256.Sum256([]byte(a.iss + "\x00" + a.sub))
	allowance := "guest_" + base64.RawURLEncoding.EncodeToString(h[:])[:16]
	allowance = lowerID(allowance)
	iss := jose.Thumbprint(s.guest.issuer.Public())
	grant, err := jose.Sign(s.guest.issuer, core.TypGrant, map[string]any{
		"ver": core.Version, "iat": now, "jti": rid("g_"), "iss": iss,
		"sub": jose.Thumbprint(agent), "sub_jwk": core.JWKMap(agent), "aud": s.Origin,
		"nbf": now, "exp": now + 3600, "requires": []any{"sponsor"},
		"permissions": []any{map[string]any{
			"id": "search", "resource": "rail:tickets", "actions": []any{"rail.search"}, "allowances": []any{allowance},
		}},
		"allowances": []any{map[string]any{"id": allowance, "unit": "count", "limit": int64(20)}},
	})
	if err != nil {
		http.Error(w, "internal error", 500)
		return
	}
	if res := core.Activate(s.state, s.cfg, grant, now); res.Decision != core.Allow {
		problem(w, res)
		return
	}
	writeJSON(w, 200, map[string]any{"grant": grant})
}

func lowerID(s string) string {
	b := []byte(s)
	for i, c := range b {
		switch {
		case c >= 'A' && c <= 'Z':
			b[i] = c + 32
		case c == '-':
			b[i] = '_'
		}
	}
	return string(b)
}

// IncidentItem is the evidence for one operation complained of.
type IncidentItem struct {
	Invocation, Assertion, Grant, Receipt string
}

// IncidentRequest builds the site's signed request to a sponsor
// (sponsor-profile 5).
func (s *Site) IncidentRequest(incidentRef, ground string, items []IncidentItem) (string, error) {
	list := make([]any, len(items))
	for i, it := range items {
		list[i] = map[string]any{"invocation": it.Invocation, "assertion": it.Assertion, "grant": it.Grant, "receipt": it.Receipt}
	}
	return jose.Sign(s.cfg.Signer, TypIncident, map[string]any{
		"ver": core.Version, "iat": s.Now().Unix(), "jti": rid("in_"), "enforcer": s.Origin,
		"incident_ref": incidentRef, "ground": ground, "items": list,
	})
}

// Grounds the test sponsor's policy accepts.
var policyGrounds = map[string]bool{"fraud": true, "abuse_of_service": true}

// Resolve handles an incident request. enforcerKey is the public key of the
// audience, which a real sponsor reads from the service's discovery document.
// On success it returns the synthetic identity behind the reference. Every
// request is recorded, refusals included.
func (sp *Sponsor) Resolve(request string, enforcerKey *ecdsa.PublicKey) (string, error) {
	sp.mu.Lock()
	defer sp.mu.Unlock()
	sp.Received++
	refuse := func(why string) (string, error) {
		sp.Refused++
		sp.Log = append(sp.Log, "refused: "+why)
		return "", errors.New(why)
	}
	p, err := jose.Parse(request, TypIncident)
	if err != nil || p.Verify(enforcerKey) != nil {
		return refuse("the request is not signed by the service the assertion was issued for")
	}
	m := p.Payload
	if len(m) != 7 {
		return refuse("the request has members this sponsor does not know")
	}
	id, _ := m["jti"].(string)
	enforcer, _ := m["enforcer"].(string)
	ref, _ := m["incident_ref"].(string)
	ground, _ := m["ground"].(string)
	items, _ := m["items"].([]any)
	who, ok := sp.refs[ref]
	if !ok || who.aud != enforcer {
		return refuse("unknown incident reference for this service")
	}
	if id == "" || sp.seen[id] {
		return refuse("this request id was already used")
	}
	if !policyGrounds[ground] {
		return refuse("the ground is not one the policy accepts")
	}
	if len(items) == 0 {
		return refuse("no operation is shown")
	}
	for _, raw := range items {
		it, _ := raw.(map[string]any)
		get := func(k string) string { s, _ := it[k].(string); return s }
		a, err := parseAssertion(get("assertion"))
		if err != nil || a.parsed.Verify(sp.key.Public()) != nil || a.incidentRef != ref || a.aud != enforcer {
			return refuse("the assertion is not ours or does not match the reference")
		}
		g, err := core.ParseGrant(get("grant"))
		if err != nil || g.Sub != a.cnf {
			return refuse("the grant is not for the sponsored agent key")
		}
		in, err := core.ParseInvocation(get("invocation"))
		if err != nil || !core.VerifyInvocation(in, g) || in.Aud != enforcer || in.Grant != g.Hash {
			return refuse("the operation is not signed by the sponsored agent key under this grant")
		}
		bound := false
		for _, e := range in.Evidence {
			if e == a.ref {
				bound = true
			}
		}
		if !bound {
			return refuse("the operation does not carry this assertion")
		}
		rp, err := jose.Parse(get("receipt"), core.TypReceipt)
		if err != nil || rp.Verify(enforcerKey) != nil || rp.Payload["op_id"] != in.OpID ||
			rp.Payload["op_hash"] != in.OpHash || rp.Payload["sub"] != g.Sub ||
			rp.Payload["grant"] != g.Hash || rp.Payload["enforcer"] != enforcer || len(it) != 4 {
			return refuse("the receipt does not match the operation")
		}
	}
	sp.seen[id] = true
	sp.Resolved++
	sp.Log = append(sp.Log, "resolved: "+ref+" ground "+ground)
	return who.person, nil
}
