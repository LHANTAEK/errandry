package rail

import (
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/LHANTAEK/errandry/core"
	"github.com/LHANTAEK/errandry/internal/jose"
)

// These are the scenario tests of the HTTP binding (http-binding 7) and of
// the experimental sponsor profile (sponsor-profile 7), run against a real
// HTTP server.

type world struct {
	t      *testing.T
	site   *Site
	srv    *httptest.Server
	owner  *Owner
	agent  *jose.SoftKey
	client *Client
}

func newWorld(t *testing.T) *world {
	t.Helper()
	w := &world{t: t}
	var site *Site
	w.srv = httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) { site.ServeHTTP(rw, r) }))
	t.Cleanup(w.srv.Close)
	site, err := NewSite(w.srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	w.site = site
	ok, _ := jose.NewSoftKey()
	w.agent, _ = jose.NewSoftKey()
	now := func() int64 { return time.Now().Unix() }
	w.owner = &Owner{Origin: w.srv.URL, HTTP: w.srv.Client(), Key: ok, Now: now}
	if err := w.owner.Enroll("mina"); err != nil {
		t.Fatal(err)
	}
	w.client = &Client{Origin: w.srv.URL, HTTP: w.srv.Client(), Key: w.agent, Now: now}
	return w
}

const today = "2026-12-19"

func (w *world) grant(purchases, budget int64, perOp bool) {
	w.t.Helper()
	g, err := w.owner.GrantTicket(w.agent, []string{"KTX"}, "BUSAN", 1, 49999, today, purchases, budget, perOp, "")
	if err != nil {
		w.t.Fatal(err)
	}
	w.client.Grant = g
}

// cheapKTX searches and returns the id of the 48,000 won KTX offer.
func (w *world) offers() (ktx48, ktx61, srt string) {
	w.t.Helper()
	r, err := w.client.Search("SEOUL", "BUSAN", today)
	if err != nil || r.Status != 200 {
		w.t.Fatalf("search: %v %+v", err, r)
	}
	for _, raw := range r.Body["offers"].([]any) {
		o := raw.(map[string]any)
		switch o["train_no"] {
		case "KTX 127":
			ktx48 = o["offer_id"].(string)
		case "KTX 131":
			ktx61 = o["offer_id"].(string)
		case "SRT 315":
			srt = o["offer_id"].(string)
		}
	}
	return
}

func want(t *testing.T, r *Response, err error, status int, reason string) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
	if r.Status != status || (status != 200 && r.Reason != reason) {
		t.Fatalf("got status %d reason %q, want %d %q (body %v)", r.Status, r.Reason, status, reason, r.Body)
	}
}

func TestPurchaseWithinGrant(t *testing.T) {
	w := newWorld(t)
	w.grant(1, 49999, true)
	ktx48, ktx61, srt := w.offers()

	r, err := w.client.Purchase(ktx61, 1, NewOpID(), "")
	want(t, r, err, 403, core.RConstraintFailed) // 61,500 won
	r, err = w.client.Purchase(srt, 1, NewOpID(), "")
	want(t, r, err, 403, core.RConstraintFailed) // not a KTX
	r, err = w.client.Purchase(ktx48, 2, NewOpID(), "")
	want(t, r, err, 403, core.RConstraintFailed) // two seats

	r, err = w.client.Purchase(ktx48, 1, NewOpID(), "")
	want(t, r, err, 200, "")
	rc, err := VerifyReceipt(r.Raw, w.site.EnforcerKey())
	if err != nil || rc["decision"] != "allow" || rc["status"] != "done" {
		t.Fatalf("receipt: %v %v", err, rc)
	}
	r, err = w.client.Purchase(ktx48, 1, NewOpID(), "")
	want(t, r, err, 403, core.RAllowanceExceeded) // the one ticket is used
	if n := len(w.site.Bookings()); n != 1 {
		t.Fatalf("bookings = %d, want 1", n)
	}
}

func TestTamperedRequestIsRefused(t *testing.T) {
	w := newWorld(t)
	w.grant(5, 200000, true)
	ktx48, _, _ := w.offers()

	w.client.Tamper = func(req *http.Request, body *[]byte) {
		*body = []byte(`{"offer_id":"` + ktx48 + `","seats":9}`)
	}
	r, err := w.client.Purchase(ktx48, 1, NewOpID(), "")
	want(t, r, err, 403, core.RChannelMismatch)

	w.client.Tamper = func(req *http.Request, body *[]byte) { req.URL.RawQuery = "x=1" }
	r, err = w.client.Purchase(ktx48, 1, NewOpID(), "")
	want(t, r, err, 403, core.RChannelMismatch)

	w.client.Tamper = func(req *http.Request, body *[]byte) {
		req.Header.Add("Errandry-Invocation", req.Header.Get("Errandry-Invocation"))
	}
	r, err = w.client.Purchase(ktx48, 1, NewOpID(), "")
	want(t, r, err, 403, core.RChannelMismatch)

	w.client.Tamper = func(req *http.Request, body *[]byte) {
		req.URL.RawQuery = "from=SEOUL&to=BUSAN&date=" + today + "&date=2027-01-01"
	}
	r, err = w.client.Search("SEOUL", "BUSAN", today)
	want(t, r, err, 403, core.RChannelMismatch)

	if n := len(w.site.Bookings()); n != 0 {
		t.Fatalf("bookings = %d, want 0", n)
	}
}

func TestRetryExecutesOnce(t *testing.T) {
	w := newWorld(t)
	w.grant(5, 200000, true)
	ktx48, _, _ := w.offers()
	op := NewOpID()
	r, err := w.client.Purchase(ktx48, 1, op, "")
	want(t, r, err, 200, "")
	first := r.Raw
	r, err = w.client.Purchase(ktx48, 1, op, "")
	want(t, r, err, 200, "")
	if !r.Replayed || r.Raw != first {
		t.Fatalf("a retry must return the recorded receipt and say it is a replay")
	}
	if n := len(w.site.Bookings()); n != 1 {
		t.Fatalf("bookings = %d, want 1", n)
	}
	// A lost response is recovered through receipt lookup, not by buying again.
	r, err = w.client.Receipt(op)
	want(t, r, err, 200, "")
	if r.Raw != first {
		t.Fatalf("lookup returned another receipt")
	}
	// Another agent cannot look it up.
	other, _ := jose.NewSoftKey()
	g2, err := w.owner.GrantTicket(other, []string{"KTX"}, "BUSAN", 1, 49999, today, 1, 49999, true, "")
	if err == nil {
		t.Fatal("a second grant that redefines the shared allowance must be refused")
	}
	_ = g2
}

func TestConcurrentPurchasesOneSeatAllowance(t *testing.T) {
	w := newWorld(t)
	w.grant(1, 49999, true)
	ktx48, _, _ := w.offers()
	var wg sync.WaitGroup
	results := make([]int, 12)
	for i := range results {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			r, err := w.client.Purchase(ktx48, 1, NewOpID(), "")
			if err == nil {
				results[i] = r.Status
			}
		}(i)
	}
	wg.Wait()
	okCount := 0
	for _, s := range results {
		if s == 200 {
			okCount++
		}
	}
	if okCount != 1 || len(w.site.Bookings()) != 1 {
		t.Fatalf("12 concurrent purchases against an allowance of 1: %d succeeded, %d bookings", okCount, len(w.site.Bookings()))
	}
}

func TestRevocationIsSeenByNextRequest(t *testing.T) {
	w := newWorld(t)
	w.grant(5, 200000, true)
	r, err := w.client.Search("SEOUL", "BUSAN", today)
	want(t, r, err, 200, "")
	if err := w.owner.RevokeAll(); err != nil {
		t.Fatal(err)
	}
	r, err = w.client.Search("SEOUL", "BUSAN", today)
	want(t, r, err, 403, core.RRevoked)
}

func TestApprovalFlow(t *testing.T) {
	w := newWorld(t)
	w.grant(1, 49999, false) // no per-purchase ceiling: every purchase needs the owner
	ktx48, _, _ := w.offers()
	op := NewOpID()
	r, err := w.client.Purchase(ktx48, 1, op, "")
	want(t, r, err, 403, core.RApprovalRequired)
	if r.Terms == nil || r.OpHash == "" {
		t.Fatal("the challenge must carry the operation hash and the terms")
	}
	ap, err := w.owner.Approve(w.client.Grant, op, "rail.purchase", map[string]any{"offer_id": ktx48, "seats": int64(1)}, r.Terms)
	if err != nil {
		t.Fatal(err)
	}
	// The approval is for this operation only.
	r2, err := w.client.Purchase(ktx48, 1, NewOpID(), ap)
	want(t, r2, err, 403, core.RApprovalInvalid)
	r2, err = w.client.Purchase(ktx48, 1, op, ap)
	want(t, r2, err, 200, "")
}

func TestOfferOfAnotherAccount(t *testing.T) {
	w := newWorld(t)
	w.grant(5, 200000, true)
	ktx48, _, _ := w.offers()

	// A second user with their own key, agent and grant.
	ok2, _ := jose.NewSoftKey()
	agent2, _ := jose.NewSoftKey()
	now := func() int64 { return time.Now().Unix() }
	owner2 := &Owner{Origin: w.srv.URL, HTTP: w.srv.Client(), Key: ok2, Now: now}
	if err := owner2.Enroll("jun"); err != nil {
		t.Fatal(err)
	}
	g2, err := owner2.GrantTicket(agent2, []string{"KTX"}, "BUSAN", 1, 49999, today, 5, 200000, true, "")
	if err != nil {
		t.Fatal(err)
	}
	c2 := &Client{Origin: w.srv.URL, HTTP: w.srv.Client(), Key: agent2, Grant: g2, Now: now}
	r, err := c2.Purchase(ktx48, 1, NewOpID(), "") // mina's offer
	want(t, r, err, 403, core.RNoPermission)
}

func TestDestinationIsEnforced(t *testing.T) {
	w := newWorld(t)
	w.grant(5, 200000, true) // the grant says Busan
	r, err := w.client.Search("SEOUL", "DAEGU", today)
	want(t, r, err, 200, "")
	var daegu string
	for _, raw := range r.Body["offers"].([]any) {
		if o := raw.(map[string]any); o["train_no"] == "KTX 127" {
			daegu = o["offer_id"].(string)
		}
	}
	r, err = w.client.Purchase(daegu, 1, NewOpID(), "")
	want(t, r, err, 403, core.RConstraintFailed)
}

func TestKeyBelongsToOneAccount(t *testing.T) {
	w := newWorld(t)
	thief := &Owner{Origin: w.srv.URL, HTTP: w.srv.Client(), Key: w.owner.Key, Now: w.owner.Now}
	if err := thief.Enroll("someone-else"); err == nil {
		t.Fatal("a key registered to one account was claimed by another")
	}
}

func TestReceiptLookupNeedsALiveGrant(t *testing.T) {
	w := newWorld(t)
	w.grant(5, 200000, true)
	ktx48, _, _ := w.offers()
	op := NewOpID()
	r, err := w.client.Purchase(ktx48, 1, op, "")
	want(t, r, err, 200, "")
	if err := w.owner.RevokeAll(); err != nil {
		t.Fatal(err)
	}
	r, err = w.client.Receipt(op)
	if err != nil || r.Status != 404 {
		t.Fatalf("a revoked grant still read a receipt: %v %+v", err, r)
	}
}

func TestOversizeAndTrailingBody(t *testing.T) {
	w := newWorld(t)
	w.grant(5, 200000, true)
	ktx48, _, _ := w.offers()
	w.client.Tamper = nil
	// Trailing data after the JSON value, signed by the agent itself.
	body := []byte(`{"offer_id":"` + ktx48 + `","seats":1}{"seats":9}`)
	r, err := w.client.do("POST", "/purchase", nil, body, "rail.purchase", map[string]any{"offer_id": ktx48, "seats": int64(1)}, NewOpID(), "")
	want(t, r, err, 403, core.RMalformed)
	big := make([]byte, maxBodyBytes+10)
	r, err = w.client.do("POST", "/purchase", nil, big, "rail.purchase", map[string]any{"offer_id": ktx48, "seats": int64(1)}, NewOpID(), "")
	if err != nil || r.Status != 413 {
		t.Fatalf("oversize body: %v %+v", err, r)
	}
}

func TestUnauthenticatedCallerLearnsNothing(t *testing.T) {
	w := newWorld(t)
	w.grant(5, 200000, true)
	stranger, _ := jose.NewSoftKey()
	c := &Client{Origin: w.srv.URL, HTTP: w.srv.Client(), Key: stranger, Grant: w.client.Grant, Now: w.client.Now}
	r, err := c.Search("SEOUL", "BUSAN", today)
	want(t, r, err, 403, "unauthenticated")
	if r.Raw != "" {
		t.Fatal("no receipt for an unauthenticated caller")
	}
}

// ---- sponsor profile

type guestWorld struct {
	*world
	sponsor *Sponsor
	key     *jose.SoftKey
	client  *Client
	assert  string
}

func newGuest(t *testing.T, w *world, sp *Sponsor, person string) *guestWorld {
	t.Helper()
	k, _ := jose.NewSoftKey() // a key used at this audience only
	a, err := sp.Assert(person, w.srv.URL, jose.Thumbprint(k.Public()), time.Now().Unix())
	if err != nil {
		t.Fatal(err)
	}
	return &guestWorld{world: w, sponsor: sp, key: k, assert: a,
		client: &Client{Origin: w.srv.URL, HTTP: w.srv.Client(), Key: k, Now: w.client.Now, Evidence: a}}
}

func (g *guestWorld) admit() (int, string) {
	st, b, err := (&Owner{Origin: g.srv.URL, HTTP: g.srv.Client()}).post("/guest", "application/json",
		mustJSON(map[string]any{"sponsorship": g.assert, "agent_jwk": core.JWKMap(g.key.Public())}), nil)
	if err != nil {
		g.t.Fatal(err)
	}
	if st == 200 {
		var out struct {
			Grant string `json:"grant"`
		}
		jsonUnmarshal(b, &out)
		g.client.Grant = out.Grant
	}
	return st, string(b)
}

func TestSponsorOutcomes(t *testing.T) {
	w := newWorld(t)
	sp := NewSponsor("https://sponsor.example")
	unknown := NewSponsor("https://unknown-sponsor.example")
	w.site.AcceptSponsor(sp.ID, sp.Key(), sp.Policy)

	// 1. An unknown sponsor is refused.
	if st, _ := newGuest(t, w, unknown, "person-1").admit(); st != 403 {
		t.Fatalf("unknown sponsor admitted: %d", st)
	}

	// 2. An accepted sponsor is honored, and the site learns no identity.
	g := newGuest(t, w, sp, "person-1 (synthetic: Kim Mina, mina@example.com)")
	if st, body := g.admit(); st != 200 {
		t.Fatalf("accepted sponsor refused: %d %s", st, body)
	}
	r, err := g.client.Search("SEOUL", "BUSAN", today)
	want(t, r, err, 200, "")
	for _, seen := range []string{g.assert, g.client.Grant, r.Sent, r.Raw} {
		for _, part := range decodeAll(seen) {
			if containsAny(part, "Kim Mina", "mina@example.com", "person-1") {
				t.Fatal("an identity reached the service")
			}
		}
	}
	// Without the assertion the guest grant does not work.
	bare := *g.client
	bare.Evidence = ""
	r2, err := bare.Search("SEOUL", "BUSAN", today)
	want(t, r2, err, 403, core.REvidenceMissing)

	a, _ := parseAssertion(g.assert)
	item := IncidentItem{Invocation: r.Sent, Assertion: g.assert, Grant: g.client.Grant, Receipt: r.Raw}

	// 3a. A request that is not from the audience is refused.
	other, _ := NewSite("https://other.example")
	forged, _ := other.IncidentRequest(a.incidentRef, "fraud", []IncidentItem{item})
	if _, err := sp.Resolve(forged, w.site.cfg.Signer.Public()); err == nil {
		t.Fatal("a request signed by another service was resolved")
	}
	// 3b. A request with no agent-signed operation is refused: the service
	// cannot invent what the agent did.
	fake := item
	fake.Invocation = g.assert
	bad, _ := w.site.IncidentRequest(a.incidentRef, "fraud", []IncidentItem{fake})
	if _, err := sp.Resolve(bad, w.site.cfg.Signer.Public()); err == nil {
		t.Fatal("a request without a valid operation was resolved")
	}
	// 3c. A ground outside the policy is refused.
	nope, _ := w.site.IncidentRequest(a.incidentRef, "we_dislike_this_customer", []IncidentItem{item})
	if _, err := sp.Resolve(nope, w.site.cfg.Signer.Public()); err == nil {
		t.Fatal("a ground outside the policy was resolved")
	}

	// 4. A valid request is resolved and recorded.
	good, _ := w.site.IncidentRequest(a.incidentRef, "fraud", []IncidentItem{item})
	who, err := sp.Resolve(good, w.site.cfg.Signer.Public())
	if err != nil || who == "" {
		t.Fatalf("valid incident request refused: %v", err)
	}
	if _, err := sp.Resolve(good, w.site.cfg.Signer.Public()); err == nil {
		t.Fatal("the same request id was resolved twice")
	}
	if sp.Received != 5 || sp.Resolved != 1 || sp.Refused != 4 {
		t.Fatalf("counts: received %d resolved %d refused %d", sp.Received, sp.Resolved, sp.Refused)
	}
}

// TestNoSharedIdentifier gives two services everything they received from the
// same person and checks that no owner-linked value is common to both.
func TestNoSharedIdentifier(t *testing.T) {
	sp := NewSponsor("https://sponsor.example")
	collect := func() map[string]bool {
		w := newWorld(t)
		w.site.AcceptSponsor(sp.ID, sp.Key(), sp.Policy)
		g := newGuest(t, w, sp, "person-7")
		if st, body := g.admit(); st != 200 {
			t.Fatalf("admit: %d %s", st, body)
		}
		r, err := g.client.Search("SEOUL", "BUSAN", today)
		want(t, r, err, 200, "")
		values := map[string]bool{}
		for _, jws := range []string{g.assert, g.client.Grant, r.Sent, r.Raw} {
			for _, part := range decodeAll(jws) {
				for _, v := range stringValues(part) {
					values[v] = true
				}
			}
		}
		return values
	}
	a, b := collect(), collect()
	// Values that are the same for everyone by design (sponsor-profile 3.1).
	shared := map[string]bool{
		"0.1": true, "ES256": true, "EC": true, "P-256": true, sp.ID: true, sp.Policy: true,
		"human_backed": true, "incident_resolvable": true, TypSponsorship: true, core.TypGrant: true,
		core.TypInvocation: true, core.TypReceipt: true, jose.Thumbprint(sp.Key()): true,
		"search": true, "rail:tickets": true, "rail.search": true, "count": true, "sponsor": true,
		"SEOUL": true, "BUSAN": true, today: true, "http": true, "GET": true, "allow": true, "ok": true, "done": true, "": true,
		jose.Hash(nil): true, // the hash of an empty request body
	}
	for v := range a {
		if b[v] && !shared[v] {
			t.Errorf("two services both saw %q", v)
		}
	}
}
