// Package rail is a small train-booking site that accepts agents through the
// Errandry HTTP binding (spec/v0.1/http-binding.md). It is a reference for
// how a real service would put an enforcer in front of its own routes.
//
// It is a test service: accounts are created by a demo-only header and no
// money moves.
package rail

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/LHANTAEK/errandry/core"
	"github.com/LHANTAEK/errandry/internal/jose"
)

// Offer is a priced seat with fixed terms (profiles/rail.md).
type Offer struct {
	ID        string `json:"offer_id"`
	TrainType string `json:"train_type"`
	TrainNo   string `json:"train_no"`
	From      string `json:"from"`
	To        string `json:"to"`
	Date      string `json:"departure_date"`
	Departs   string `json:"departs"`
	UnitKRW   int64  `json:"unit_krw"`
	FeeKRW    int64  `json:"fee_krw"`
	account   string
	expires   int64
}

// Booking is a completed purchase.
type Booking struct {
	ID       string `json:"booking_id"`
	Account  string `json:"account"`
	OfferID  string `json:"offer_id"`
	Seats    int64  `json:"seats"`
	TotalKRW int64  `json:"total_krw"`
	OpID     string `json:"op_id"`
	opKey    string
}

type train struct {
	typ, no, departs string
	unit, fee        int64
}

var timetable = []train{
	{"KTX", "KTX 127", "09:00", 46300, 1700},
	{"KTX", "KTX 131", "10:30", 59800, 1700},
	{"SRT", "SRT 315", "09:40", 44100, 1500},
	{"MUGUNGHWA", "MUGUNGHWA 1203", "08:10", 28600, 0},
}

// Site is the booking service with its enforcer.
type Site struct {
	Origin string
	Now    func() time.Time

	mu       sync.Mutex
	cfg      *core.Config
	state    *core.State
	accounts map[string]string // issuer thumbprint -> account
	offers   map[string]*Offer
	bookings []Booking
	seq      int
	guest    *guestDesk
}

// NewSite creates a site with a fresh enforcer key and empty state.
func NewSite(origin string) (*Site, error) {
	ek, err := jose.NewSoftKey()
	if err != nil {
		return nil, err
	}
	return &Site{
		Origin: origin, Now: time.Now,
		cfg: &core.Config{EnforcerID: origin, MaxSkew: 60, Signer: ek,
			Actions: map[string]string{"rail.search": "rail:", "rail.purchase": "rail:", "errandry.receipt": "errandry:"}},
		state:    core.NewState(),
		accounts: map[string]string{},
		offers:   map[string]*Offer{},
	}, nil
}

// Bookings returns a copy of the completed bookings.
func (s *Site) Bookings() []Booking {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]Booking(nil), s.bookings...)
}

// EnforcerKey returns the public key that signs this site's receipts.
func (s *Site) EnforcerKey() map[string]any { return core.JWKMap(s.cfg.Signer.Public()) }

func (s *Site) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	switch {
	case r.URL.Path == "/.well-known/errandry.json" && r.Method == http.MethodGet:
		s.mu.Lock()
		sponsors := s.sponsorList()
		s.mu.Unlock()
		writeJSON(w, 200, map[string]any{
			"ver": core.Version, "enforcer": s.Origin, "enforcer_key": s.EnforcerKey(),
			"profiles": []string{s.Origin + "/errandry/profiles/rail.json"},
			"endpoints": map[string]string{
				"enroll": s.Origin + "/account/errandry/keys", "activate": s.Origin + "/errandry/grants",
				"revoke": s.Origin + "/errandry/revoke", "receipt": s.Origin + "/errandry/receipt",
			},
			"sponsors": sponsors,
		})
	case r.URL.Path == "/account/errandry/keys" && r.Method == http.MethodPost:
		s.handleEnroll(w, r)
	case r.URL.Path == "/errandry/grants" && r.Method == http.MethodPost:
		s.handleControl(w, r, func(jws string, now int64) core.Result { return core.Activate(s.state, s.cfg, jws, now) })
	case r.URL.Path == "/errandry/revoke" && r.Method == http.MethodPost:
		s.handleControl(w, r, func(jws string, now int64) core.Result { return core.Revoke(s.state, s.cfg, jws, now) })
	case r.URL.Path == "/offers" && r.Method == http.MethodGet:
		s.handleOperation(w, r, "rail.search")
	case r.URL.Path == "/purchase" && r.Method == http.MethodPost:
		s.handleOperation(w, r, "rail.purchase")
	case r.URL.Path == "/errandry/receipt" && r.Method == http.MethodPost:
		s.handleOperation(w, r, "errandry.receipt")
	case r.URL.Path == "/guest" && r.Method == http.MethodPost:
		s.handleGuest(w, r)
	case r.URL.Path == "/errandry/incident" && r.Method == http.MethodPost:
		http.Error(w, "incident requests go to the sponsor, not to the service", 404)
	default:
		http.NotFound(w, r)
	}
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

// invocationProblem answers a denied invocation. A caller that failed before
// the end of step 3 learns one code and nothing else (core 6.5). res.Grant is
// set only once the caller passed step 3.
func invocationProblem(w http.ResponseWriter, res core.Result) {
	if res.Grant == nil {
		res = core.Result{Decision: core.Deny, Reason: "unauthenticated"}
	}
	problem(w, res)
}

func problem(w http.ResponseWriter, res core.Result) {
	if res.Receipt != "" {
		w.Header().Set("Errandry-Receipt", res.Receipt)
	}
	body := map[string]any{
		"type": "https://errandry.dev/reasons/" + res.Reason, "title": res.Reason, "status": 403, "reason": res.Reason,
	}
	if res.Decision == core.ApprovalRequired {
		body["op_hash"] = res.OpHash
		body["terms"] = res.Terms
	}
	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(403)
	json.NewEncoder(w).Encode(body)
}

// handleEnroll registers a user key against an account. In a real service
// this route sits behind the user's ordinary login. Here the account is named
// by a header, which is why this is a test service.
func (s *Site) handleEnroll(w http.ResponseWriter, r *http.Request) {
	account := r.Header.Get("X-Demo-Login")
	var body struct {
		JWK map[string]any `json:"jwk"`
	}
	if account == "" || json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&body) != nil {
		http.Error(w, "sign in first", 401)
		return
	}
	j := jose.PublicJWK{}
	b, _ := json.Marshal(body.JWK)
	if json.Unmarshal(b, &j) != nil {
		http.Error(w, "bad key", 400)
		return
	}
	pub, err := jose.FromJWK(j)
	if err != nil {
		http.Error(w, "bad key", 400)
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	iss := jose.Thumbprint(pub)
	// A key belongs to one account for good. Another account cannot claim it.
	if owner, taken := s.accounts[iss]; taken && owner != account {
		http.Error(w, "this key is registered to another account", 409)
		return
	}
	s.state.Enroll[iss] = core.Enrolled{JWK: core.JWKMap(pub), Patterns: []string{"rail:tickets"}}
	s.accounts[iss] = account
	w.WriteHeader(204)
}

func (s *Site) handleControl(w http.ResponseWriter, r *http.Request, fn func(jws string, now int64) core.Result) {
	b, err := io.ReadAll(io.LimitReader(r.Body, 1<<18))
	if err != nil {
		http.Error(w, "bad body", 400)
		return
	}
	s.mu.Lock()
	res := fn(strings.TrimSpace(string(b)), s.Now().Unix())
	s.mu.Unlock()
	if res.Decision != core.Allow {
		problem(w, res)
		return
	}
	w.WriteHeader(204)
}

const (
	maxHeaderBytes = 16384
	maxBodyBytes   = 1 << 16
)

// checkChannel is the HTTP binding's channel check (http-binding 4).
func (s *Site) checkChannel(r *http.Request, body []byte) func(*core.Invocation) bool {
	return func(in *core.Invocation) bool {
		ch := in.Channel
		if len(ch) != 4 || ch["kind"] != "http" || ch["htm"] != r.Method {
			return false
		}
		if ch["htu"] != s.Origin+r.RequestURI {
			return false
		}
		sum := sha256.Sum256(body)
		return ch["body"] == base64.RawURLEncoding.EncodeToString(sum[:])
	}
}

// cleanTarget rejects request targets the binding refuses outright.
func cleanTarget(r *http.Request) bool {
	t := r.RequestURI
	low := strings.ToLower(t)
	if !strings.HasPrefix(t, "/") || strings.Contains(low, "%2f") || strings.Contains(low, "%5c") {
		return false
	}
	path := t
	if i := strings.Index(t, "?"); i >= 0 {
		path = t[:i]
	}
	for _, seg := range strings.Split(path, "/") {
		if seg == "." || seg == ".." {
			return false
		}
	}
	q, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil {
		return false
	}
	for _, v := range q {
		if len(v) != 1 {
			return false
		}
	}
	return r.Header.Get("Content-Encoding") == ""
}

func (s *Site) handleOperation(w http.ResponseWriter, r *http.Request, action string) {
	total := 0
	single := true
	for _, name := range []string{"Errandry-Invocation", "Errandry-Approval", "Errandry-Evidence"} {
		vals := r.Header.Values(name)
		if len(vals) > 1 {
			single = false
		}
		for _, v := range vals {
			total += len(v)
		}
	}
	if total > maxHeaderBytes {
		http.Error(w, "Errandry headers too large", 431)
		return
	}
	inJWS := r.Header.Get("Errandry-Invocation")
	if inJWS == "" {
		// No agent protocol on this request. A real site would run its own
		// sign-in here. This test site has no human path.
		http.Error(w, "this route accepts Errandry invocations only", 401)
		return
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, maxBodyBytes+1))
	if err != nil {
		http.Error(w, "bad body", 400)
		return
	}
	if len(body) > maxBodyBytes {
		http.Error(w, "body too large", 413)
		return
	}
	var evidence []string
	if ev := r.Header.Get("Errandry-Evidence"); ev != "" {
		evidence = []string{ev}
	}
	now := s.Now()

	s.mu.Lock()
	var run func() (any, string) // executes the operation; returns the response and the outcome
	req := core.Request{
		Invocation: inJWS, Approval: r.Header.Get("Errandry-Approval"), Evidence: evidence,
		CheckChannel: func(in *core.Invocation) bool {
			return single && cleanTarget(r) && s.checkChannel(r, body)(in)
		},
		CheckEvidence: s.checkEvidence(now.Unix()),
		Resolve: func(in *core.Invocation, g *core.Grant) (*core.Operation, string) {
			if in.Action != action {
				return nil, core.RNoPermission
			}
			account := s.accounts[g.Iss]
			if gid, ok := s.guestAccount(g, evidence); ok {
				account = gid
			}
			if account == "" {
				return nil, core.RNoPermission
			}
			var op *core.Operation
			var why string
			op, run, why = s.resolve(in, g, account, r, body, now)
			if why == "" && len(in.Evidence) == 1 {
				// The assertion becomes part of the terms, so the receipt covers it.
				op.Facts["sponsor_ref"] = in.Evidence[0]
			}
			return op, why
		},
	}
	var res core.Result
	if action == "errandry.receipt" {
		res = s.receiptLookup(req, now.Unix())
		s.mu.Unlock()
		if res.Receipt == "" {
			http.Error(w, "no such operation", 404)
			return
		}
		w.Header().Set("Errandry-Receipt", res.Receipt)
		writeJSON(w, 200, map[string]any{"decision": res.Decision, "reason": res.Reason, "status": res.Status})
		return
	}
	res = core.Decide(s.state, s.cfg, req, now.Unix())
	if res.Decision != core.Allow {
		s.mu.Unlock()
		invocationProblem(w, res)
		return
	}
	if res.Replayed {
		booking := s.bookingFor(res)
		s.mu.Unlock()
		w.Header().Set("Errandry-Receipt", res.Receipt)
		w.Header().Set("Errandry-Replayed", "true")
		writeJSON(w, 200, map[string]any{"replayed": true, "status": res.Status, "booking": booking})
		return
	}
	// The reservation is committed. The site's own transaction follows.
	in, _ := core.ParseInvocation(inJWS)
	out, outcome := run()
	res = core.Finish(s.state, s.cfg, res, in, outcome, true, s.Now().Unix())
	s.mu.Unlock()
	w.Header().Set("Errandry-Receipt", res.Receipt)
	if outcome != core.StatusDone {
		writeJSON(w, 409, map[string]any{"status": outcome, "error": out})
		return
	}
	writeJSON(w, 200, out)
}

// bookingFor finds the booking made by one operation. The key is the whole
// operation identity (issuer, agent, operation id), so the same operation id
// used by another account never matches. The caller holds the lock.
func (s *Site) bookingFor(res core.Result) any {
	for _, b := range s.bookings {
		if b.opKey == res.OpKey {
			return b
		}
	}
	return nil
}

// resolve maps the verified request to the operation (profiles/rail.md) and
// checks that the mapping equals the invocation.
func (s *Site) resolve(in *core.Invocation, g *core.Grant, account string, r *http.Request, body []byte, now time.Time) (*core.Operation, func() (any, string), string) {
	if in.Resource != "rail:tickets" {
		return nil, nil, core.RNoPermission
	}
	switch in.Action {
	case "rail.search":
		q := r.URL.Query()
		from, to, date := q.Get("from"), q.Get("to"), q.Get("date")
		if len(in.Args) != 3 || in.Args["from"] != from || in.Args["to"] != to || in.Args["date"] != date ||
			len(q) != 3 || from == "" || to == "" || date == "" {
			return nil, nil, core.RMalformed
		}
		op := &core.Operation{Resource: "rail:tickets",
			Facts:   map[string]any{"from": from, "to": to, "departure_date": date},
			Effects: []string{"read"}, Charges: map[string]int64{"count": 1}}
		run := func() (any, string) {
			var offers []*Offer
			for _, t := range timetable {
				s.seq++
				o := &Offer{ID: fmt.Sprintf("of_%04d", s.seq), TrainType: t.typ, TrainNo: t.no, From: from, To: to,
					Date: date, Departs: t.departs, UnitKRW: t.unit, FeeKRW: t.fee,
					account: account, expires: now.Unix() + 600}
				s.offers[o.ID] = o
				offers = append(offers, o)
			}
			return map[string]any{"offers": offers}, core.StatusDone
		}
		return op, run, ""
	case "rail.purchase":
		var b struct {
			OfferID string `json:"offer_id"`
			Seats   int64  `json:"seats"`
		}
		// A closed schema, and nothing after the one JSON value.
		dec := json.NewDecoder(strings.NewReader(string(body)))
		dec.DisallowUnknownFields()
		if dec.Decode(&b) != nil || dec.Decode(&struct{}{}) != io.EOF ||
			len(in.Args) != 2 || in.Args["offer_id"] != b.OfferID || in.Args["seats"] != b.Seats {
			return nil, nil, core.RMalformed
		}
		if b.Seats < 1 || b.Seats > 9 {
			return nil, nil, core.RMalformed
		}
		// The offer must exist, be unexpired, and belong to this account.
		o := s.offers[b.OfferID]
		if o == nil || o.account != account || now.Unix() >= o.expires {
			return nil, nil, core.RNoPermission
		}
		total := o.UnitKRW*b.Seats + o.FeeKRW
		op := &core.Operation{Resource: "rail:tickets",
			Facts: map[string]any{"train_type": o.TrainType, "from": o.From, "to": o.To, "departure_date": o.Date,
				"seats": b.Seats, "total_krw": total, "refundable": "yes"},
			Effects: []string{"spend", "irreversible"}, Charges: map[string]int64{"count": 1, "krw": total}, MoneyUnit: "krw"}
		run := func() (any, string) {
			s.seq++
			bk := Booking{ID: fmt.Sprintf("bk_%04d", s.seq), Account: account, OfferID: o.ID, Seats: b.Seats, TotalKRW: total,
				OpID: in.OpID, opKey: g.Iss + " " + g.Sub + " " + in.OpID}
			s.bookings = append(s.bookings, bk)
			return map[string]any{"booking": bk, "train": o.TrainNo, "departs": o.Departs}, core.StatusDone
		}
		return op, run, ""
	}
	return nil, nil, core.RNoPermission
}

// receiptLookup implements http-binding 5.1: authenticate the caller with
// steps 1 to 5 of the decision, then return the stored receipt.
func (s *Site) receiptLookup(req core.Request, now int64) core.Result {
	in, err := core.ParseInvocation(req.Invocation)
	if err != nil || in.Action != "errandry.receipt" || in.Resource != "errandry:receipts" {
		return core.Result{}
	}
	sg, ok := s.state.Grants[in.Grant]
	if !ok || sg.Iss != in.Iss {
		return core.Result{}
	}
	g, err := core.ParseGrant(sg.JWS)
	if err != nil || in.Kid != g.Sub || !core.VerifyInvocation(in, g) || in.Aud != s.Origin ||
		now-in.Iat > 60 || in.Iat-now > 60 || !req.CheckChannel(in) {
		return core.Result{}
	}
	// Step 5: the grant must still stand. A revoked or expired grant cannot
	// be used to read receipts either.
	mark, marked := s.state.Marks[g.Iss]
	if _, enrolled := s.state.Enroll[g.Iss]; !enrolled || sg.Status != core.GrantActive ||
		(marked && mark >= g.Iat) || now < g.Nbf || now >= g.Exp {
		return core.Result{}
	}
	opID, _ := in.Args["op_id"].(string)
	rec, ok := s.state.Ops[g.Iss+" "+g.Sub+" "+opID]
	if !ok || len(in.Args) != 1 {
		return core.Result{}
	}
	return core.Result{Decision: rec.Decision, Reason: rec.Reason, Status: rec.Status, Receipt: rec.Receipt}
}
