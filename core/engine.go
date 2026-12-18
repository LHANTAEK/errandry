package core

import (
	"crypto/ecdsa"
	"sort"
	"strings"

	"github.com/LHANTAEK/errandry/internal/jose"
)

// Decisions.
const (
	Allow            = "allow"
	Deny             = "deny"
	ApprovalRequired = "approval_required"
)

// Reason codes (core 6.5).
const (
	ROK                    = "ok"
	RApprovalRequired      = "approval_required"
	RMalformed             = "malformed"
	RUnsupportedVersion    = "unsupported_version"
	RUnknownIssuer         = "unknown_issuer"
	RBadSignature          = "bad_signature"
	RWrongAudience         = "wrong_audience"
	RNotYetValid           = "not_yet_valid"
	RExpired               = "expired"
	RIssuerNotAuthorized   = "issuer_not_authorized"
	RJtiConflict           = "jti_conflict"
	RUnknownReplacement    = "unknown_replacement"
	RAllowanceConflict     = "allowance_conflict"
	RUnknownGrant          = "unknown_grant"
	RHolderMismatch        = "holder_mismatch"
	RStale                 = "stale"
	RChannelMismatch       = "channel_mismatch"
	RRevoked               = "revoked"
	RReplaced              = "replaced"
	ROpConflict            = "op_conflict"
	RInProgress            = "in_progress"
	RNoPermission          = "no_permission"
	RConstraintFailed      = "constraint_failed"
	RUnsupportedConstraint = "unsupported_constraint"
	REvidenceMissing       = "evidence_missing"
	REvidenceInvalid       = "evidence_invalid"
	RApprovalInvalid       = "approval_invalid"
	RAllowanceExceeded     = "allowance_exceeded"
	RStateUnavailable      = "state_unavailable"
)

// Operation statuses.
const (
	StatusNone     = "none"
	StatusReserved = "reserved"
	StatusDone     = "done"
	StatusFailed   = "failed"
	StatusUnknown  = "unknown"
)

// Grant statuses in the store.
const (
	GrantActive  = "active"
	GrantRetired = "retired"
	GrantRevoked = "revoked"
)

// Config is what an enforcer is configured with.
type Config struct {
	EnforcerID string
	MaxSkew    int64
	// Actions maps each action name to the prefix every resource name of its
	// profile starts with, for example "fs.read" to "fs:".
	Actions map[string]string
	// Special maps a profile-specific pattern to the prefix it covers, for
	// example "calendar:*" to "calendar:" (core 4.2).
	Special map[string]string
	// Signer is the enforcer key. It signs receipts.
	Signer jose.Signer
}

// Enrolled is one enrollment entry (core 2.1).
type Enrolled struct {
	JWK      map[string]any `json:"jwk"`
	Patterns []string       `json:"patterns"`
}

// StoredGrant is a grant the enforcer knows.
type StoredGrant struct {
	Iss    string `json:"iss"`
	Jti    string `json:"jti"`
	Status string `json:"status"`
	JWS    string `json:"jws"`
}

// Counter is the stored state of one allowance.
type Counter struct {
	Unit     string `json:"unit"`
	Limit    int64  `json:"limit"`
	PerOp    int64  `json:"per_op"`
	HasPerOp bool   `json:"has_per_op"`
	Consumed int64  `json:"consumed"`
}

// OpRecord is one entry of the operation log.
type OpRecord struct {
	OpHash   string           `json:"op_hash"`
	Grant    string           `json:"grant"`
	Status   string           `json:"status"`
	Decision string           `json:"decision"`
	Reason   string           `json:"reason"`
	Receipt  string           `json:"receipt"`
	Terms    string           `json:"terms"`
	Charged  map[string]int64 `json:"charged"`
	At       int64            `json:"at"`    // time of reservation
	OpID     string           `json:"op_id"` // kept so recovery can issue the receipt
	Iss      string           `json:"iss"`
	Sub      string           `json:"sub"`
}

// State is everything core section 8 lists. Maps are keyed by issuer first.
type State struct {
	Enroll     map[string]Enrolled            `json:"enroll"`
	Grants     map[string]*StoredGrant        `json:"grants"`     // by grant hash
	RevokedJti map[string]map[string]bool     `json:"revoked"`    // iss -> jti
	Marks      map[string]int64               `json:"marks"`      // iss -> time
	Allowances map[string]map[string]*Counter `json:"allowances"` // iss -> id
	Ops        map[string]*OpRecord           `json:"ops"`        // "iss sub op_id"
	Used       map[string]bool                `json:"used"`       // "iss jti"
	Heads      map[string]string              `json:"heads"`      // iss -> hash
	Receipts   map[string][]string            `json:"receipts"`   // iss -> receipt JWS, oldest first
	Clock      int64                          `json:"clock"`
}

// NewState returns an empty state.
func NewState() *State {
	return &State{
		Enroll: map[string]Enrolled{}, Grants: map[string]*StoredGrant{},
		RevokedJti: map[string]map[string]bool{}, Marks: map[string]int64{},
		Allowances: map[string]map[string]*Counter{}, Ops: map[string]*OpRecord{},
		Used: map[string]bool{}, Heads: map[string]string{}, Receipts: map[string][]string{},
	}
}

func opKey(iss, sub, opID string) string { return iss + " " + sub + " " + opID }

// Result is the outcome of a procedure.
type Result struct {
	Decision string
	Reason   string
	Status   string
	Replayed bool
	Receipt  string
	OpHash   string
	Terms    map[string]any // set for approval_required and allow
	OpKey    string         // set when an operation was reserved
	Grant    *Grant         // set once the grant was found
	Selected string         // id of the selected permission
}

func deny(reason string) Result { return Result{Decision: Deny, Reason: reason, Status: StatusNone} }

// tick enforces the clock high-water mark (core 3.5).
func (s *State) tick(now int64) bool {
	if now < s.Clock {
		return false
	}
	s.Clock = now
	return true
}

func (s *State) issuerKey(iss string) *ecdsa.PublicKey {
	e, ok := s.Enroll[iss]
	if !ok {
		return nil
	}
	pub, err := parseJWK(e.JWK)
	if err != nil || jose.Thumbprint(pub) != iss {
		return nil
	}
	return pub
}

// Covers reports whether a pattern covers a concrete resource name (core 4.2).
func (c *Config) Covers(pattern, name string) bool {
	if pattern == name {
		return true
	}
	if prefix, ok := c.Special[pattern]; ok {
		return strings.HasPrefix(name, prefix)
	}
	if strings.HasSuffix(pattern, "/*") {
		p := strings.TrimSuffix(pattern, "/*")
		return name == p || strings.HasPrefix(name, p+"/")
	}
	return false
}

// authorizes reports whether enrolled pattern e covers everything granted
// pattern g covers.
func (c *Config) authorizes(e, g string) bool {
	if e == g {
		return true
	}
	if _, ok := c.Special[g]; ok {
		return false // a profile pattern is authorized only by itself
	}
	if !strings.HasSuffix(g, "/*") {
		return c.Covers(e, g) // an exact grant: check the one name
	}
	// A subtree grant Q/* is contained in P/* when Q is P or lies under P.
	// Comparing the pattern strings would be wrong: with enrollment
	// fs:/d/*/* the string fs:/d/* equals P, yet as a pattern it covers
	// the siblings of the enrolled directory.
	q := strings.TrimSuffix(g, "/*")
	if prefix, ok := c.Special[e]; ok {
		return strings.HasPrefix(q, prefix)
	}
	if strings.HasSuffix(e, "/*") {
		p := strings.TrimSuffix(e, "/*")
		return q == p || strings.HasPrefix(q, p+"/")
	}
	return false
}

func (s *State) activeGrantsOf(iss string) []*Grant {
	var out []*Grant
	for _, sg := range s.Grants {
		if sg.Iss == iss && sg.Status == GrantActive {
			if g, err := ParseGrant(sg.JWS); err == nil {
				out = append(out, g)
			}
		}
	}
	return out
}

func (s *State) findJti(iss, jti string) (hash string, sg *StoredGrant) {
	for h, g := range s.Grants {
		if g.Iss == iss && g.Jti == jti {
			return h, g
		}
	}
	return "", nil
}

// Activate is core 6.3.
func Activate(s *State, c *Config, grantJWS string, now int64) Result {
	if !s.tick(now) {
		return deny(RStateUnavailable)
	}
	g, err := ParseGrant(grantJWS)
	if err != nil {
		return deny(reasonOf(err))
	}
	pub := s.issuerKey(g.Iss)
	if g.Iss != g.Kid || pub == nil {
		return deny(RUnknownIssuer)
	}
	if g.parsed.Verify(pub) != nil {
		return deny(RBadSignature)
	}
	if g.Aud != c.EnforcerID {
		return deny(RWrongAudience)
	}
	if g.Iat > now {
		return deny(RNotYetValid)
	}
	if now >= g.Exp {
		return deny(RExpired)
	}
	patterns := s.Enroll[g.Iss].Patterns
	for _, p := range g.Permissions {
		ok := false
		for _, e := range patterns {
			if c.authorizes(e, p.Resource) {
				ok = true
				break
			}
		}
		if !ok {
			return deny(RIssuerNotAuthorized)
		}
	}
	for _, p := range g.Permissions {
		for _, a := range p.Actions {
			prefix, ok := c.Actions[a]
			if !ok || !strings.HasPrefix(p.Resource, prefix) {
				return deny(RMalformed)
			}
		}
	}
	mark, marked := s.Marks[g.Iss]
	if marked && mark >= g.Iat {
		return deny(RRevoked)
	}
	if sg, ok := s.Grants[g.Hash]; ok && sg.Status == GrantActive {
		return Result{Decision: Allow, Reason: ROK, Status: StatusNone, Grant: g}
	}
	if _, sg := s.findJti(g.Iss, g.Jti); sg != nil || s.RevokedJti[g.Iss][g.Jti] {
		return deny(RJtiConflict)
	}
	// A replaced grant must be active now. Accepting a retired one would let
	// two successors of the same grant both be live.
	replaced := map[string]bool{}
	for _, j := range g.Replaces {
		_, sg := s.findJti(g.Iss, j)
		if sg == nil || sg.Status != GrantActive {
			return deny(RUnknownReplacement)
		}
		if old, err := ParseGrant(sg.JWS); err != nil || (marked && mark >= old.Iat) {
			return deny(RUnknownReplacement)
		}
		replaced[j] = true
	}
	stored := s.Allowances[g.Iss]
	for _, a := range g.Allowances {
		cur, ok := stored[a.ID]
		if !ok {
			continue
		}
		if cur.Unit != a.Unit {
			return deny(RAllowanceConflict)
		}
		if cur.Limit == a.Limit && cur.HasPerOp == a.HasPerOp && cur.PerOp == a.PerOp {
			continue
		}
		for _, other := range s.activeGrantsOf(g.Iss) {
			if replaced[other.Jti] || (marked && mark >= other.Iat) {
				continue
			}
			for _, oa := range other.Allowances {
				if oa.ID == a.ID {
					return deny(RAllowanceConflict)
				}
			}
		}
	}
	// Commit.
	s.Grants[g.Hash] = &StoredGrant{Iss: g.Iss, Jti: g.Jti, Status: GrantActive, JWS: g.JWS}
	for j := range replaced {
		if _, sg := s.findJti(g.Iss, j); sg != nil && sg.Status == GrantActive {
			sg.Status = GrantRetired
		}
	}
	if s.Allowances[g.Iss] == nil {
		s.Allowances[g.Iss] = map[string]*Counter{}
	}
	for _, a := range g.Allowances {
		cur := s.Allowances[g.Iss][a.ID]
		if cur == nil {
			cur = &Counter{Unit: a.Unit}
			s.Allowances[g.Iss][a.ID] = cur
		}
		cur.Limit, cur.PerOp, cur.HasPerOp = a.Limit, a.PerOp, a.HasPerOp
	}
	return Result{Decision: Allow, Reason: ROK, Status: StatusNone, Grant: g}
}

// Operation is what a profile reports about one invocation (core 5).
type Operation struct {
	Resource  string           // concrete resource name
	Facts     map[string]any   // string or int64 values
	Effects   []string         // subset of read, write, irreversible, spend, disclose
	Charges   map[string]int64 // unit -> amount; always includes count: 1
	MoneyUnit string           // unit of the spend charge, if the action spends
}

// Request is the input of a decision.
type Request struct {
	Invocation string
	Approval   string   // "" when none
	Evidence   []string // evidence JWS objects, possibly empty
	// CheckChannel is the binding's check of the invocation's channel
	// member against the transport (step 4).
	CheckChannel func(in *Invocation) bool
	// Resolve derives the operation (step 7). It returns a reason code
	// other than "" to deny, normally no_permission or malformed.
	Resolve func(in *Invocation, g *Grant) (*Operation, string)
	// CheckEvidence implements step 9 for grants that require evidence. It
	// returns "" on success or evidence_missing / evidence_invalid.
	CheckEvidence func(in *Invocation, g *Grant, evidence []string) string
}

// Decide runs steps 1 to 11 of core 6.4 on s. The caller must hold the state
// lock and must persist s before executing when the result is allow and not
// replayed. After execution the caller calls Finish.
func Decide(s *State, c *Config, r Request, now int64) Result {
	if !s.tick(now) {
		return deny(RStateUnavailable)
	}
	// Step 1.
	in, err := ParseInvocation(r.Invocation)
	if err != nil {
		return deny(reasonOf(err))
	}
	var ap *Approval
	if r.Approval != "" {
		if ap, err = ParseApproval(r.Approval); err != nil {
			return deny(reasonOf(err))
		}
	}
	if (ap != nil) != (in.Approval != "") || (ap != nil && ap.Hash != in.Approval) {
		return deny(RMalformed)
	}
	if len(r.Evidence) != len(in.Evidence) {
		return deny(RMalformed)
	}
	for i, e := range r.Evidence {
		if jose.Ref(e) != in.Evidence[i] {
			return deny(RMalformed)
		}
	}
	// Step 2.
	sg, ok := s.Grants[in.Grant]
	if !ok || sg.Iss != in.Iss {
		return deny(RUnknownGrant)
	}
	g, err := ParseGrant(sg.JWS)
	if err != nil {
		return deny(RStateUnavailable)
	}
	// Step 3.
	if in.Kid != g.Sub {
		return deny(RHolderMismatch)
	}
	if in.parsed.Verify(g.SubKey) != nil {
		return deny(RBadSignature)
	}
	// The caller is authenticated from here on: denials get receipts.
	res := func(decision, reason string, terms map[string]any) Result {
		out := Result{Decision: decision, Reason: reason, Status: StatusNone, OpHash: in.OpHash, Grant: g, Terms: terms}
		termsHash := ""
		if terms != nil {
			termsHash, _ = jose.HashObject(terms)
		}
		rc, err := s.addReceipt(c, g, in, decision, reason, StatusNone, termsHash, now)
		if err != nil {
			return deny(RStateUnavailable)
		}
		out.Receipt = rc
		return out
	}
	// Step 4.
	if in.Aud != c.EnforcerID {
		return res(Deny, RWrongAudience, nil)
	}
	if d := now - in.Iat; d > c.MaxSkew || -d > c.MaxSkew {
		return res(Deny, RStale, nil)
	}
	if r.CheckChannel == nil || !r.CheckChannel(in) {
		return res(Deny, RChannelMismatch, nil)
	}
	// Step 5.
	issKey := s.issuerKey(g.Iss)
	if issKey == nil {
		return res(Deny, RUnknownIssuer, nil)
	}
	if mark, ok := s.Marks[g.Iss]; sg.Status == GrantRevoked || (ok && mark >= g.Iat) {
		return res(Deny, RRevoked, nil)
	}
	if sg.Status == GrantRetired {
		return res(Deny, RReplaced, nil)
	}
	if now < g.Nbf {
		return res(Deny, RNotYetValid, nil)
	}
	if now >= g.Exp {
		return res(Deny, RExpired, nil)
	}
	// Step 6.
	key := opKey(g.Iss, g.Sub, in.OpID)
	if rec, ok := s.Ops[key]; ok {
		if rec.OpHash != in.OpHash {
			return res(Deny, ROpConflict, nil)
		}
		if rec.Status == StatusReserved {
			return res(Deny, RInProgress, nil)
		}
		return Result{Decision: rec.Decision, Reason: rec.Reason, Status: rec.Status, Replayed: true,
			Receipt: rec.Receipt, OpHash: rec.OpHash, Grant: g, OpKey: key}
	}
	// Step 7.
	if r.Resolve == nil {
		return res(Deny, RNoPermission, nil)
	}
	op, why := r.Resolve(in, g)
	if why != "" {
		return res(Deny, why, nil)
	}
	if op.Resource != in.Resource {
		return res(Deny, RNoPermission, nil)
	}
	var candidates []*Permission
	for i := range g.Permissions {
		p := &g.Permissions[i]
		if !c.Covers(p.Resource, op.Resource) {
			continue
		}
		for _, a := range p.Actions {
			if a == in.Action {
				candidates = append(candidates, p)
				break
			}
		}
	}
	if len(candidates) == 0 {
		return res(Deny, RNoPermission, nil)
	}
	for unit, amount := range op.Charges {
		if amount < 0 || amount > maxSafe || !reUnit.MatchString(unit) {
			return res(Deny, RMalformed, nil)
		}
	}
	if op.Charges["count"] != 1 {
		return res(Deny, RMalformed, nil)
	}
	terms := Terms(op.Facts, op.Effects, op.Charges)
	termsHash, err := jose.HashObject(terms)
	if err != nil {
		return res(Deny, RMalformed, nil)
	}
	// Step 8.
	var selected *Permission
	allUnsupported := true
	for _, p := range candidates {
		pass, unsupported := true, false
		for name, t := range p.Constraints {
			fact, exists := op.Facts[name]
			switch evalTest(fact, exists, t) {
			case testFail:
				pass = false
			case testUnsupported:
				unsupported = true
			}
		}
		if !unsupported {
			allUnsupported = false
		}
		if pass && !unsupported {
			selected = p
			break
		}
	}
	if selected == nil {
		if allUnsupported {
			return res(Deny, RUnsupportedConstraint, terms)
		}
		return res(Deny, RConstraintFailed, terms)
	}
	// Step 9.
	if len(g.Requires) > 0 {
		if r.CheckEvidence == nil {
			return res(Deny, REvidenceMissing, terms)
		}
		if why := r.CheckEvidence(in, g, r.Evidence); why != "" {
			return res(Deny, why, terms)
		}
	}
	// Step 10a.
	counters := s.Allowances[g.Iss]
	type debit struct {
		c      *Counter
		id     string
		amount int64
	}
	var debits []debit
	for _, id := range selected.Allowances {
		cur := counters[id]
		if cur == nil {
			return res(Deny, RStateUnavailable, terms)
		}
		charge, ok := op.Charges[cur.Unit]
		if !ok {
			return res(Deny, RMalformed, terms)
		}
		if charge > cur.Limit-cur.Consumed || cur.Consumed > cur.Limit || (cur.HasPerOp && charge > cur.PerOp) {
			return res(Deny, RAllowanceExceeded, terms)
		}
		debits = append(debits, debit{cur, id, charge})
	}
	// Step 10b.
	if ap != nil {
		okAp := ap.Kid == ap.Iss && ap.Iss == g.Iss && ap.parsed.Verify(issKey) == nil &&
			ap.Aud == c.EnforcerID && ap.Grant == g.Hash && ap.OpHash == in.OpHash &&
			ap.Term == termsHash && ap.Iat <= now && now < ap.Exp && !s.Used[g.Iss+" "+ap.Jti]
		if !okAp {
			return res(Deny, RApprovalInvalid, terms)
		}
	}
	// Step 10c.
	if ap == nil && !standing(selected, g, op) {
		return res(ApprovalRequired, RApprovalRequired, terms)
	}
	// Step 11.
	charged := map[string]int64{}
	for _, d := range debits {
		d.c.Consumed += d.amount
		charged[d.id] = d.amount
	}
	if ap != nil {
		s.Used[g.Iss+" "+ap.Jti] = true
	}
	s.Ops[key] = &OpRecord{OpHash: in.OpHash, Grant: g.Hash, Status: StatusReserved, Decision: Allow, Reason: ROK,
		Terms: termsHash, Charged: charged, At: now, OpID: in.OpID, Iss: g.Iss, Sub: g.Sub}
	return Result{Decision: Allow, Reason: ROK, Status: StatusReserved, OpHash: in.OpHash, Terms: terms,
		OpKey: key, Grant: g, Selected: selected.ID}
}

const maxSafe = 1<<53 - 1

// standing reports whether the permission carries standing authority for
// every dangerous effect of the operation (core 5.3).
func standing(p *Permission, g *Grant, op *Operation) bool {
	units := map[string]Allowance{}
	for _, id := range p.Allowances {
		for _, a := range g.Allowances {
			if a.ID == id {
				units[a.Unit] = a
			}
		}
	}
	for _, e := range op.Effects {
		switch e {
		case "read", "write":
		case "irreversible":
			if _, ok := units["count"]; !ok {
				return false
			}
		case "spend":
			a, ok := units[op.MoneyUnit]
			if !ok || op.MoneyUnit == "" || op.MoneyUnit == "count" || !a.HasPerOp {
				return false
			}
		default: // disclose and anything unknown
			return false
		}
	}
	return true
}

const (
	testPass = iota
	testFail
	testUnsupported
)

func evalTest(fact any, exists bool, t Test) int {
	if !exists {
		return testUnsupported
	}
	b := func(ok bool) int {
		if ok {
			return testPass
		}
		return testFail
	}
	fs, fIsStr := fact.(string)
	fi, fIsInt := fact.(int64)
	if !fIsStr && !fIsInt {
		return testUnsupported
	}
	switch t.Op {
	case "eq":
		if vs, ok := t.Value.(string); ok && fIsStr {
			return b(fs == vs)
		}
		if vi, ok := t.Value.(int64); ok && fIsInt {
			return b(fi == vi)
		}
	case "in":
		l, ok := t.Value.([]any)
		if !ok || !fIsStr {
			break
		}
		vals, ok := stringList(l, 1, 256, nil)
		if !ok {
			break
		}
		for _, v := range vals {
			if v == fs {
				return testPass
			}
		}
		return testFail
	case "max":
		if vi, ok := t.Value.(int64); ok && fIsInt {
			return b(fi <= vi)
		}
	case "min":
		if vi, ok := t.Value.(int64); ok && fIsInt {
			return b(fi >= vi)
		}
	case "between":
		l, ok := t.Value.([]any)
		if !ok || len(l) != 2 || !fIsInt {
			break
		}
		lo, ok1 := l[0].(int64)
		hi, ok2 := l[1].(int64)
		if !ok1 || !ok2 || lo > hi {
			break
		}
		return b(lo <= fi && fi <= hi)
	case "prefix":
		vs, ok := t.Value.(string)
		if !ok || !fIsStr || !strings.HasSuffix(vs, "/") {
			break
		}
		return b(strings.HasPrefix(fs, vs) || fs == strings.TrimSuffix(vs, "/"))
	}
	return testUnsupported
}

// addReceipt signs a receipt, appends it to the issuer's chain and returns it.
func (s *State) addReceipt(c *Config, g *Grant, in *Invocation, decision, reason, status, terms string, now int64) (string, error) {
	return s.signReceipt(c, g.Iss, g.Sub, g.Hash, in.OpID, in.OpHash, decision, reason, status, terms, now)
}

func (s *State) signReceipt(c *Config, iss, sub, grant, opID, opHash, decision, reason, status, terms string, now int64) (string, error) {
	payload := map[string]any{
		"ver": Version, "iat": now, "enforcer": c.EnforcerID,
		"iss": iss, "sub": sub, "grant": grant,
		"op_id": opID, "op_hash": opHash,
		"decision": decision, "reason": reason, "status": status,
		"terms": terms, "prev": s.Heads[iss],
	}
	jws, err := jose.Sign(c.Signer, TypReceipt, payload)
	if err != nil {
		return "", err
	}
	s.Heads[iss] = jose.Hash([]byte(jws))
	s.Receipts[iss] = append(s.Receipts[iss], jws)
	return jws, nil
}

// RecoverStale finishes reservations older than olderThan seconds as unknown
// (core 6.4 step 12): the enforcer that made them stopped before recording an
// outcome. Charges are kept and the operation is never run again. It returns
// how many reservations it closed.
func RecoverStale(s *State, c *Config, now, olderThan int64) int {
	if now < s.Clock {
		return 0
	}
	n := 0
	for _, rec := range s.Ops {
		if rec.Status != StatusReserved || rec.OpID == "" || now-rec.At < olderThan {
			continue
		}
		rc, err := s.signReceipt(c, rec.Iss, rec.Sub, rec.Grant, rec.OpID, rec.OpHash, Allow, ROK, StatusUnknown, rec.Terms, now)
		if err != nil {
			continue
		}
		rec.Status, rec.Receipt = StatusUnknown, rc
		n++
	}
	return n
}

// Finish is step 12 of core 6.4: record the outcome of an executed operation
// and issue its receipt. refund says whether a failed operation returns its
// charges (the profile decides).
func Finish(s *State, c *Config, r Result, in *Invocation, outcome string, refund bool, now int64) Result {
	rec, ok := s.Ops[r.OpKey]
	if !ok || rec.Status != StatusReserved || !s.tick(now) {
		return deny(RStateUnavailable)
	}
	if outcome != StatusDone && outcome != StatusFailed {
		outcome = StatusUnknown
	}
	if outcome == StatusFailed && refund {
		for id, amount := range rec.Charged {
			if cur := s.Allowances[r.Grant.Iss][id]; cur != nil {
				cur.Consumed -= amount
			}
		}
	}
	rec.Status = outcome
	rc, err := s.addReceipt(c, r.Grant, in, Allow, ROK, outcome, rec.Terms, now)
	if err != nil {
		return deny(RStateUnavailable)
	}
	rec.Receipt = rc
	r.Status, r.Receipt = outcome, rc
	return r
}

// Revoke applies a signed revocation (core 7.1).
func Revoke(s *State, c *Config, jws string, now int64) Result {
	if !s.tick(now) {
		return deny(RStateUnavailable)
	}
	r, err := ParseRevocation(jws)
	if err != nil {
		return deny(reasonOf(err))
	}
	pub := s.issuerKey(r.Iss)
	if r.Iss != r.Kid || pub == nil {
		return deny(RUnknownIssuer)
	}
	if r.parsed.Verify(pub) != nil {
		return deny(RBadSignature)
	}
	if r.Aud != c.EnforcerID {
		return deny(RWrongAudience)
	}
	if r.Iat > now {
		return deny(RNotYetValid)
	}
	if r.All {
		s.RevokeAll(r.Iss, r.Iat)
	} else {
		s.RevokeOne(r.Iss, r.Jti)
	}
	return Result{Decision: Allow, Reason: ROK, Status: StatusNone}
}

// Unenroll removes an issuer key (core 2.1). Removal is permanent for the
// grants that existed: it also sets the revoke-all mark, so enrolling the same
// key again does not bring old grants back.
func (s *State) Unenroll(iss string, now int64) {
	delete(s.Enroll, iss)
	s.RevokeAll(iss, now)
}

// VerifyInvocation checks an invocation's signature against the grant's
// agent key. Bindings use it for actions that only need steps 1 to 5.
func VerifyInvocation(in *Invocation, g *Grant) bool {
	return in.Kid == g.Sub && in.parsed.Verify(g.SubKey) == nil
}

// RevokeOne is the restrict-only control path for one grant.
func (s *State) RevokeOne(iss, jti string) {
	if s.RevokedJti[iss] == nil {
		s.RevokedJti[iss] = map[string]bool{}
	}
	s.RevokedJti[iss][jti] = true
	if _, sg := s.findJti(iss, jti); sg != nil {
		sg.Status = GrantRevoked
	}
}

// RevokeAll is the restrict-only control path for every grant of an issuer
// issued at or before the given time.
func (s *State) RevokeAll(iss string, at int64) {
	if cur, ok := s.Marks[iss]; !ok || at > cur {
		s.Marks[iss] = at
	}
}

// View is the signature-independent part of the state, used to compare two
// implementations.
func (s *State) View() map[string]any {
	grants := map[string]any{}
	for _, g := range s.Grants {
		grants[g.Iss+" "+g.Jti] = g.Status
	}
	revoked := []any{}
	for iss, m := range s.RevokedJti {
		for jti := range m {
			revoked = append(revoked, iss+" "+jti)
		}
	}
	sort.Slice(revoked, func(i, j int) bool { return revoked[i].(string) < revoked[j].(string) })
	marks := map[string]any{}
	for iss, t := range s.Marks {
		marks[iss] = t
	}
	allow := map[string]any{}
	for iss, m := range s.Allowances {
		for id, c := range m {
			e := map[string]any{"unit": c.Unit, "limit": c.Limit, "consumed": c.Consumed}
			if c.HasPerOp {
				e["per_op"] = c.PerOp
			}
			allow[iss+" "+id] = e
		}
	}
	ops := map[string]any{}
	for k, o := range s.Ops {
		ops[k] = map[string]any{"op_hash": o.OpHash, "status": o.Status, "decision": o.Decision, "reason": o.Reason}
	}
	used := []any{}
	for k := range s.Used {
		used = append(used, k)
	}
	sort.Slice(used, func(i, j int) bool { return used[i].(string) < used[j].(string) })
	receipts := map[string]any{}
	for iss, l := range s.Receipts {
		receipts[iss] = int64(len(l))
	}
	return map[string]any{"grants": grants, "revoked": revoked, "marks": marks, "allowances": allow,
		"ops": ops, "used": used, "receipts": receipts, "clock": s.Clock}
}
