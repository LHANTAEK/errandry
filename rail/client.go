package rail

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"

	"github.com/LHANTAEK/errandry/core"
	"github.com/LHANTAEK/errandry/internal/jose"
)

// Client is the agent side of the HTTP binding: it signs one invocation per
// request. It never holds the user's password or session.
type Client struct {
	Origin string
	HTTP   *http.Client
	Key    *jose.SoftKey // the agent key
	Grant  string        // the grant JWS
	Now    func() int64
	// Evidence is sent with every request when set (sponsor profile).
	Evidence string
	// Tamper, when set, changes the request after it was signed. Tests and
	// the demo use it to show that the enforcer notices.
	Tamper func(req *http.Request, body *[]byte)
}

// Response is what the site answered.
type Response struct {
	Status   int
	Reason   string         // reason code when denied
	Body     map[string]any // parsed JSON body
	Receipt  map[string]any // verified receipt payload, when one was sent
	Raw      string         // receipt JWS
	Replayed bool
	OpID     string
	OpHash   string
	Terms    map[string]any
	Sent     string // the invocation JWS that was sent
}

// NewOpID returns a fresh operation id.
func NewOpID() string { return rid("op_") }

func (c *Client) do(method, path string, query url.Values, body []byte, action string, args map[string]any, opID, approval string) (*Response, error) {
	target := path
	if len(query) > 0 {
		target += "?" + query.Encode()
	}
	g, err := core.ParseGrant(c.Grant)
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256(body)
	resource := "rail:tickets"
	if action == "errandry.receipt" {
		resource = "errandry:receipts"
	}
	payload := map[string]any{
		"ver": core.Version, "iat": c.Now(), "iss": g.Iss, "grant": g.Hash, "op_id": opID, "aud": c.Origin,
		"resource": resource, "action": action, "args": args,
		"channel": map[string]any{"kind": "http", "htm": method, "htu": c.Origin + target,
			"body": base64.RawURLEncoding.EncodeToString(sum[:])},
	}
	if approval != "" {
		payload["approval"] = jose.Ref(approval)
	}
	if c.Evidence != "" {
		payload["evidence"] = []any{jose.Ref(c.Evidence)}
	}
	inv, err := jose.Sign(c.Key, core.TypInvocation, payload)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequest(method, c.Origin+target, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Errandry-Invocation", inv)
	if approval != "" {
		req.Header.Set("Errandry-Approval", approval)
	}
	if c.Evidence != "" {
		req.Header.Set("Errandry-Evidence", c.Evidence)
	}
	if c.Tamper != nil {
		c.Tamper(req, &body)
	}
	if len(body) > 0 {
		req.Body = io.NopCloser(bytes.NewReader(body))
		req.ContentLength = int64(len(body))
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	out := &Response{Status: resp.StatusCode, Raw: resp.Header.Get("Errandry-Receipt"), OpID: opID, Sent: inv,
		Replayed: resp.Header.Get("Errandry-Replayed") == "true"}
	json.Unmarshal(raw, &out.Body)
	if out.Body != nil {
		out.Reason, _ = out.Body["reason"].(string)
		out.OpHash, _ = out.Body["op_hash"].(string)
		out.Terms, _ = out.Body["terms"].(map[string]any)
	}
	if out.Reason == "" && resp.StatusCode >= 400 {
		out.Reason = fmt.Sprintf("http_%d", resp.StatusCode)
	}
	return out, nil
}

// VerifyReceipt checks a receipt against the site's published enforcer key
// and returns its payload.
func VerifyReceipt(receipt string, enforcerJWK map[string]any) (map[string]any, error) {
	b, _ := json.Marshal(enforcerJWK)
	var j jose.PublicJWK
	if err := json.Unmarshal(b, &j); err != nil {
		return nil, err
	}
	pub, err := jose.FromJWK(j)
	if err != nil {
		return nil, err
	}
	p, err := jose.Parse(receipt, core.TypReceipt)
	if err != nil {
		return nil, err
	}
	if err := p.Verify(pub); err != nil {
		return nil, err
	}
	return p.Payload, nil
}

// Search asks for offers.
func (c *Client) Search(from, to, date string) (*Response, error) {
	q := url.Values{"from": {from}, "to": {to}, "date": {date}}
	return c.do("GET", "/offers", q, nil, "rail.search", map[string]any{"from": from, "to": to, "date": date}, NewOpID(), "")
}

// Purchase buys seats on an offer. opID identifies the intended purchase; a
// retry must reuse it.
func (c *Client) Purchase(offerID string, seats int64, opID, approval string) (*Response, error) {
	body, _ := json.Marshal(map[string]any{"offer_id": offerID, "seats": seats})
	return c.do("POST", "/purchase", nil, body, "rail.purchase", map[string]any{"offer_id": offerID, "seats": seats}, opID, approval)
}

// Receipt asks what happened to an earlier operation (http-binding 5.1).
func (c *Client) Receipt(opID string) (*Response, error) {
	return c.do("POST", "/errandry/receipt", nil, nil, "errandry.receipt", map[string]any{"op_id": opID}, NewOpID(), "")
}

// Owner is the user's side for the HTTP binding: it holds the owner key,
// enrolls it, signs grants, approvals and revocations.
type Owner struct {
	Origin string
	HTTP   *http.Client
	Key    *jose.SoftKey
	Now    func() int64
}

func (o *Owner) post(path, contentType string, body []byte, header map[string]string) (int, []byte, error) {
	req, _ := http.NewRequest("POST", o.Origin+path, bytes.NewReader(body))
	req.Header.Set("Content-Type", contentType)
	for k, v := range header {
		req.Header.Set(k, v)
	}
	resp, err := o.HTTP.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	return resp.StatusCode, b, nil
}

// Enroll registers the owner key with the account. account stands in for
// the user's ordinary sign-in on this test site.
func (o *Owner) Enroll(account string) error {
	body, _ := json.Marshal(map[string]any{"jwk": core.JWKMap(o.Key.Public())})
	st, _, err := o.post("/account/errandry/keys", "application/json", body, map[string]string{"X-Demo-Login": account})
	if err == nil && st != 204 {
		err = fmt.Errorf("enroll: status %d", st)
	}
	return err
}

// GrantTicket signs and activates the grant used throughout the docs: search
// freely; buy trains of the given types to one destination, at most seats seats per purchase,
// total at most maxKRW per purchase, on one date; at most purchases purchases
// and budgetKRW in total. perOp false leaves out the per-purchase ceiling, so
// each purchase needs the owner's approval.
func (o *Owner) GrantTicket(agent *jose.SoftKey, trainTypes []string, to string, seats, maxKRW int64, date string, purchases, budgetKRW int64, perOp bool, replaces string) (string, error) {
	types := make([]any, len(trainTypes))
	for i, t := range trainTypes {
		types[i] = t
	}
	now := o.Now()
	spend := map[string]any{"id": "spend", "unit": "krw", "limit": budgetKRW}
	if perOp {
		spend["per_op"] = maxKRW
	}
	payload := map[string]any{
		"ver": core.Version, "iat": now, "jti": rid("g_"), "iss": jose.Thumbprint(o.Key.Public()),
		"sub": jose.Thumbprint(agent.Public()), "sub_jwk": core.JWKMap(agent.Public()), "aud": o.Origin,
		"nbf": now, "exp": now + 8*3600,
		"permissions": []any{
			map[string]any{"id": "search", "resource": "rail:tickets", "actions": []any{"rail.search"}},
			map[string]any{"id": "buy", "resource": "rail:tickets", "actions": []any{"rail.purchase"},
				"constraints": map[string]any{
					"train_type":     map[string]any{"op": "in", "value": types},
					"to":             map[string]any{"op": "eq", "value": to},
					"seats":          map[string]any{"op": "max", "value": seats},
					"total_krw":      map[string]any{"op": "max", "value": maxKRW},
					"departure_date": map[string]any{"op": "eq", "value": date},
				},
				"allowances": []any{"tickets", "spend"}},
		},
		"allowances": []any{map[string]any{"id": "tickets", "unit": "count", "limit": purchases}, spend},
	}
	if replaces != "" {
		payload["replaces"] = []any{replaces}
	}
	jws, err := jose.Sign(o.Key, core.TypGrant, payload)
	if err != nil {
		return "", err
	}
	st, b, err := o.post("/errandry/grants", "application/jose", []byte(jws), nil)
	if err != nil {
		return "", err
	}
	if st != 204 {
		return "", fmt.Errorf("the site refused the grant: %s", b)
	}
	return jws, nil
}

// Approve signs an approval for one operation. It takes the operation and
// the terms as the owner was shown them and computes both hashes itself; it
// never signs a hash it was handed (core 6.2).
func (o *Owner) Approve(grantJWS, opID, action string, args, terms map[string]any) (string, error) {
	th, err := jose.HashObject(normalize(terms).(map[string]any))
	if err != nil {
		return "", err
	}
	opHash, err := jose.HashObject(map[string]any{
		"action": action, "args": normalize(args), "aud": o.Origin, "grant": jose.Ref(grantJWS),
		"op_id": opID, "resource": "rail:tickets",
	})
	if err != nil {
		return "", err
	}
	now := o.Now()
	return jose.Sign(o.Key, core.TypApproval, map[string]any{
		"ver": core.Version, "iat": now, "jti": rid("ap_"), "iss": jose.Thumbprint(o.Key.Public()),
		"aud": o.Origin, "grant": jose.Ref(grantJWS), "op_hash": opHash, "terms": th, "exp": now + 300,
	})
}

// RevokeAll revokes every grant the owner issued to this site.
func (o *Owner) RevokeAll() error {
	jws, err := jose.Sign(o.Key, core.TypRevocation, map[string]any{
		"ver": core.Version, "iat": o.Now(), "iss": jose.Thumbprint(o.Key.Public()), "aud": o.Origin, "all": true,
	})
	if err != nil {
		return err
	}
	st, b, err := o.post("/errandry/revoke", "application/jose", []byte(jws), nil)
	if err == nil && st != 204 {
		err = fmt.Errorf("revoke: %s", b)
	}
	return err
}

// normalize turns JSON-decoded numbers back into int64.
func normalize(v any) any {
	switch t := v.(type) {
	case float64:
		return int64(t)
	case map[string]any:
		out := map[string]any{}
		for k, e := range t {
			out[k] = normalize(e)
		}
		return out
	case []any:
		out := make([]any, len(t))
		for i, e := range t {
			out[i] = normalize(e)
		}
		return out
	}
	return v
}
