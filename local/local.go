// Package local is the Errandry local binding: an enforcer in front of
// files and a calendar on a personal computer (spec/v0.1/local-binding.md).
package local

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/LHANTAEK/errandry/core"
	"github.com/LHANTAEK/errandry/internal/jose"
	"github.com/LHANTAEK/errandry/internal/keys"
	"github.com/LHANTAEK/errandry/store"
)

// Enforcer is a local enforcer rooted at a home directory.
type Enforcer struct {
	Home  string
	Store *store.Store
	Cfg   *core.Config
	// Now is the clock. Tests replace it.
	Now func() time.Time
}

var reLabel = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,31}$`)

// DefaultHome is $ERRANDRY_HOME or ~/.errandry.
func DefaultHome() string {
	if h := os.Getenv("ERRANDRY_HOME"); h != "" {
		return h
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".errandry")
}

func randID(prefix string) string {
	b := make([]byte, 16)
	rand.Read(b)
	return prefix + base64.RawURLEncoding.EncodeToString(b)
}

func randHex(n int) string {
	b := make([]byte, n)
	rand.Read(b)
	return fmt.Sprintf("%x", b)
}

// Init creates a home directory: owner key, enforcer key, empty state, and
// the enrollment of the owner key for local resources.
func Init(home string) (*Enforcer, error) {
	st := store.Open(home)
	if err := st.Init(); err != nil {
		return nil, err
	}
	owner, err := keys.Create(filepath.Join(home, "owner.key"))
	if err != nil {
		return nil, err
	}
	if _, err := keys.Create(filepath.Join(home, "enforcer.key")); err != nil {
		return nil, err
	}
	e, err := Open(home)
	if err != nil {
		return nil, err
	}
	err = e.Store.Update(func(s *core.State) error {
		s.Enroll[jose.Thumbprint(owner.Public())] = core.Enrolled{
			JWK: core.JWKMap(owner.Public()), Patterns: []string{"fs:/*", "calendar:*"},
		}
		return nil
	})
	return e, err
}

// Open loads an existing home directory.
func Open(home string) (*Enforcer, error) {
	ek, err := keys.Load(filepath.Join(home, "enforcer.key"))
	if err != nil {
		return nil, fmt.Errorf("no Errandry home at %s (run: errandry init): %w", home, err)
	}
	return &Enforcer{
		Home:  home,
		Store: store.Open(home),
		Cfg: &core.Config{
			EnforcerID: "local:" + jose.Thumbprint(ek.Public()),
			MaxSkew:    60, Actions: Actions, Special: Special, Signer: ek,
		},
		Now: time.Now,
	}, nil
}

func (e *Enforcer) agentKeyPath(label string) string {
	return filepath.Join(e.Home, "agents", label+".key")
}

// AddAgent creates the key for an adapter label.
func (e *Enforcer) AddAgent(label string) (*jose.SoftKey, error) {
	if !reLabel.MatchString(label) {
		return nil, errors.New("agent label must be lower-case letters, digits and dashes")
	}
	return keys.Create(e.agentKeyPath(label))
}

// Agents lists the installed adapter labels.
func (e *Enforcer) Agents() []string {
	files, _ := filepath.Glob(filepath.Join(e.Home, "agents", "*.key"))
	var out []string
	for _, f := range files {
		out = append(out, strings.TrimSuffix(filepath.Base(f), ".key"))
	}
	sort.Strings(out)
	return out
}

func (e *Enforcer) owner() (*jose.SoftKey, error) {
	return keys.Load(filepath.Join(e.Home, "owner.key"))
}

// CalendarDir returns the configured calendar source directory, or "".
func (e *Enforcer) CalendarDir() string {
	b, err := os.ReadFile(filepath.Join(e.Home, "calendar-source"))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

// SetCalendarDir records where .ics files are read from.
func (e *Enforcer) SetCalendarDir(dir string) error {
	return os.WriteFile(filepath.Join(e.Home, "calendar-source"), []byte(dir+"\n"), 0o600)
}

// GrantSpec is what the owner tool asks for. It expands to one grant.
type GrantSpec struct {
	Label       string
	Permissions []map[string]any
	Allowances  []map[string]any
	Duration    time.Duration
}

// Grant signs and activates a grant for an agent. This is the only place the
// owner key signs a grant.
func (e *Enforcer) Grant(spec GrantSpec) (*core.Grant, error) {
	owner, err := e.owner()
	if err != nil {
		return nil, err
	}
	agent, err := keys.Load(e.agentKeyPath(spec.Label))
	if err != nil {
		return nil, fmt.Errorf("unknown agent %q (run: errandry install %s)", spec.Label, spec.Label)
	}
	if spec.Duration <= 0 {
		spec.Duration = 8 * time.Hour
	}
	if spec.Duration > 30*24*time.Hour {
		return nil, errors.New("a grant lasts at most 30 days")
	}
	now := e.Now().Unix()
	perms := make([]any, len(spec.Permissions))
	for i, p := range spec.Permissions {
		perms[i] = p
	}
	payload := map[string]any{
		"ver": core.Version, "iat": now, "jti": randID("g_"),
		"iss": jose.Thumbprint(owner.Public()), "sub": jose.Thumbprint(agent.Public()),
		"sub_jwk": core.JWKMap(agent.Public()), "aud": e.Cfg.EnforcerID,
		"nbf": now, "exp": now + int64(spec.Duration/time.Second), "permissions": perms,
	}
	if len(spec.Allowances) > 0 {
		al := make([]any, len(spec.Allowances))
		for i, a := range spec.Allowances {
			al[i] = a
		}
		payload["allowances"] = al
	}
	jws, err := jose.Sign(owner, core.TypGrant, payload)
	if err != nil {
		return nil, err
	}
	var res core.Result
	if err := e.Store.Update(func(s *core.State) error {
		res = core.Activate(s, e.Cfg, jws, now)
		return nil
	}); err != nil {
		return nil, err
	}
	if res.Decision != core.Allow {
		return nil, fmt.Errorf("the enforcer refused the grant: %s", res.Reason)
	}
	return res.Grant, nil
}

// LiveGrant is an active, unexpired grant with its allowance counters.
type LiveGrant struct {
	Grant    *core.Grant
	Label    string
	Counters map[string]core.Counter
}

// Live lists active grants that have not expired, newest first. label ""
// means every agent.
func (e *Enforcer) Live(label string) ([]LiveGrant, error) { return e.list(label, true) }

// list returns grants newest first. With liveOnly false it also returns
// grants that are expired, retired or revoked.
func (e *Enforcer) list(label string, liveOnly bool) ([]LiveGrant, error) {
	labels := map[string]string{}
	for _, l := range e.Agents() {
		if k, err := keys.Load(e.agentKeyPath(l)); err == nil {
			labels[jose.Thumbprint(k.Public())] = l
		}
	}
	now := e.Now().Unix()
	var out []LiveGrant
	err := e.Store.Update(func(s *core.State) error {
		for _, sg := range s.Grants {
			g, err := core.ParseGrant(sg.JWS)
			if err != nil {
				continue
			}
			mark, marked := s.Marks[g.Iss]
			if liveOnly && (sg.Status != core.GrantActive || now >= g.Exp || (marked && mark >= g.Iat)) {
				continue
			}
			l := labels[g.Sub]
			if label != "" && l != label {
				continue
			}
			lg := LiveGrant{Grant: g, Label: l, Counters: map[string]core.Counter{}}
			for _, a := range g.Allowances {
				if c := s.Allowances[g.Iss][a.ID]; c != nil {
					lg.Counters[a.ID] = *c
				}
			}
			out = append(out, lg)
		}
		return nil
	})
	sort.Slice(out, func(i, j int) bool {
		if out[i].Grant.Iat != out[j].Grant.Iat {
			return out[i].Grant.Iat > out[j].Grant.Iat
		}
		return out[i].Grant.Jti < out[j].Grant.Jti
	})
	return out, err
}

// Revoke revokes one grant by id prefix, every grant of one agent, or with
// label "" and jti "" every grant. It uses the restrict-only control path,
// so it needs no owner key (core 7.1).
func (e *Enforcer) Revoke(label, jtiPrefix string) (int, error) {
	live, err := e.Live(label)
	if err != nil {
		return 0, err
	}
	n := 0
	err = e.Store.Update(func(s *core.State) error {
		if label == "" && jtiPrefix == "" {
			for iss := range s.Enroll {
				s.RevokeAll(iss, e.Now().Unix())
			}
			n = len(live)
			return nil
		}
		for _, lg := range live {
			if jtiPrefix == "" || strings.HasPrefix(lg.Grant.Jti, jtiPrefix) {
				s.RevokeOne(lg.Grant.Iss, lg.Grant.Jti)
				n++
			}
		}
		return nil
	})
	return n, err
}

// staleAfter is how long a reservation may stay open before another process
// treats its owner as dead. Local operations finish in well under a second.
const staleAfter = 120

// CallResult is what an adapter gets back for one tool call.
type CallResult struct {
	Decision string
	Reason   string
	Status   string
	Output   string // result of the operation when it ran
	Hint     string // one line the owner could act on, for denials
	Receipt  string
}

// Pending is an operation waiting for the owner's approval.
type Pending struct {
	Label  string         `json:"label"`
	Grant  string         `json:"grant"`
	OpID   string         `json:"op_id"`
	Action string         `json:"action"`
	Args   map[string]any `json:"args"`
	OpHash string         `json:"op_hash"`
	Terms  map[string]any `json:"terms"`
	At     int64          `json:"at"`
}

func (e *Enforcer) pendingPath(key string) string {
	return filepath.Join(e.Home, "pending", key+".json")
}
func (e *Enforcer) approvedPath(opHash string) string {
	return filepath.Join(e.Home, "approved", opHash+".jws")
}

func resourceName(action string, args map[string]any) string {
	if strings.HasPrefix(action, "fs.") {
		p, _ := args["path"].(string)
		return "fs:" + p
	}
	c, _ := args["calendar"].(string)
	return "calendar:" + c
}

// Call runs one operation for the adapter with the given label.
func (e *Enforcer) Call(label, action string, args map[string]any) CallResult {
	return e.call(label, action, args, false)
}

// Check decides and records an operation that the host itself will execute
// (the hook surface, local binding 4.2). The enforcer does not see the
// outcome, so a hook-covered path is never more than GUARDED.
func (e *Enforcer) Check(label, action string, args map[string]any) CallResult {
	return e.call(label, action, args, true)
}

func (e *Enforcer) call(label, action string, args map[string]any, decideOnly bool) CallResult {
	fail := func(reason, hint string) CallResult {
		return CallResult{Decision: core.Deny, Reason: reason, Status: core.StatusNone, Hint: hint}
	}
	if _, ok := Actions[action]; !ok {
		return fail(core.RMalformed, "unknown action")
	}
	agent, err := keys.Load(e.agentKeyPath(label))
	if err != nil {
		return fail(core.RUnknownGrant, "this adapter is not installed")
	}
	resource := resourceName(action, args)
	// Choose the newest live grant that has a permission for this action and
	// resource. If none is live, fall back to the newest dead one, so the
	// agent learns that its grant was revoked or expired.
	var g *core.Grant
	for _, liveOnly := range []bool{true, false} {
		grants, err := e.list(label, liveOnly)
		if err != nil {
			return fail(core.RStateUnavailable, "the Errandry state could not be read")
		}
		for _, lg := range grants {
			for _, p := range lg.Grant.Permissions {
				if !e.Cfg.Covers(p.Resource, resource) {
					continue
				}
				for _, a := range p.Actions {
					if a == action && g == nil {
						g = lg.Grant
					}
				}
			}
		}
		if g != nil {
			break
		}
	}
	if g == nil {
		return fail(core.RNoPermission, suggest(label, action, args))
	}

	// A pending approval for the same request continues with the same operation id.
	pkey, _ := jose.HashObject(map[string]any{"label": label, "action": action, "args": args, "grant": g.Hash})
	opID := randID("op_")
	var approval string
	if b, err := os.ReadFile(e.pendingPath(pkey)); err == nil {
		var p Pending
		if json.Unmarshal(b, &p) == nil && p.OpID != "" {
			opID = p.OpID
			if ab, err := os.ReadFile(e.approvedPath(p.OpHash)); err == nil {
				approval = strings.TrimSpace(string(ab))
			}
		}
	}
	now := e.Now()
	payload := map[string]any{
		"ver": core.Version, "iat": now.Unix(), "iss": g.Iss, "grant": g.Hash, "op_id": opID,
		"aud": e.Cfg.EnforcerID, "resource": resource, "action": action, "args": args,
		"channel": map[string]any{"kind": "local", "adapter": label, "session": ""},
	}
	if approval != "" {
		payload["approval"] = jose.Ref(approval)
	}
	inJWS, err := jose.Sign(agent, core.TypInvocation, payload)
	if err != nil {
		return fail(core.RMalformed, "the request could not be encoded")
	}

	var prep *prepared
	req := core.Request{
		Invocation: inJWS, Approval: approval,
		CheckChannel: func(in *core.Invocation) bool {
			return in.Channel["kind"] == "local" && in.Channel["adapter"] == label
		},
		Resolve: func(in *core.Invocation, g *core.Grant) (*core.Operation, string) {
			var why string
			if strings.HasPrefix(in.Action, "fs.") {
				prep, why = prepareFS(in, g)
			} else {
				prep, why = prepareCalendar(in, e.CalendarDir(), now)
			}
			if why != "" {
				return nil, why
			}
			return prep.op, ""
		},
	}
	var res core.Result
	if err := e.Store.Update(func(s *core.State) error {
		// A reservation left behind by a process that died is finished as
		// unknown before anything new is decided (core 6.4 step 12).
		core.RecoverStale(s, e.Cfg, now.Unix(), staleAfter)
		res = core.Decide(s, e.Cfg, req, now.Unix())
		return nil
	}); err != nil {
		return fail(core.RStateUnavailable, "the Errandry state could not be read")
	}
	if prep != nil {
		defer prep.done()
	}
	out := CallResult{Decision: res.Decision, Reason: res.Reason, Status: res.Status, Receipt: res.Receipt}
	switch {
	case res.Decision == core.ApprovalRequired:
		p := Pending{Label: label, Grant: g.Hash, OpID: opID, Action: action, Args: args,
			OpHash: res.OpHash, Terms: res.Terms, At: now.Unix()}
		b, _ := json.MarshalIndent(p, "", "  ")
		os.MkdirAll(filepath.Dir(e.pendingPath(pkey)), 0o700)
		os.WriteFile(e.pendingPath(pkey), b, 0o600)
		out.Hint = "The owner has to approve this exact operation. Ask them to run: errandry approve"
		return out
	case res.Decision != core.Allow:
		out.Hint = hintFor(res.Reason, label, action, args)
		return out
	case res.Replayed:
		out.Hint = "This operation already ran. It was not run again."
		return out
	}
	// The reservation is committed. Execute through the checked handle, then record.
	var output string
	var execErr error
	outcome := core.StatusDone
	if decideOnly {
		// The host will execute. The enforcer authorized the operation and
		// does not see what happens, which is exactly what "unknown" means.
		outcome = core.StatusUnknown
	} else if output, execErr = prep.exec(); execErr != nil {
		outcome = core.StatusFailed
		var u errUncertain
		if errors.As(execErr, &u) {
			outcome = core.StatusUnknown // the effect may have happened: keep the charges
		}
	}
	in, _ := core.ParseInvocation(inJWS)
	if err := e.Store.Update(func(s *core.State) error {
		res = core.Finish(s, e.Cfg, res, in, outcome, true, e.Now().Unix())
		return nil
	}); err != nil {
		return fail(core.RStateUnavailable, "the outcome could not be recorded")
	}
	os.Remove(e.pendingPath(pkey))
	os.Remove(e.approvedPath(res.OpHash))
	if res.Decision != core.Allow {
		return fail(core.RStateUnavailable, "the outcome could not be recorded")
	}
	out.Status, out.Receipt, out.Output = res.Status, res.Receipt, output
	if execErr != nil {
		out.Output = "the operation was allowed but did not complete"
		if outcome == core.StatusUnknown {
			out.Output = "the operation was allowed and its outcome is unknown; it will not be run again"
		}
	}
	return out
}

// PendingApprovals lists operations waiting for the owner.
func (e *Enforcer) PendingApprovals() []Pending {
	files, _ := filepath.Glob(filepath.Join(e.Home, "pending", "*.json"))
	var out []Pending
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			continue
		}
		var p Pending
		if json.Unmarshal(b, &p) == nil {
			if _, err := os.Stat(e.approvedPath(p.OpHash)); err != nil {
				out = append(out, p)
			}
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].At < out[j].At })
	return out
}

// Approve signs an approval for a pending operation with the owner key. It
// recomputes the operation hash and the terms hash from the pending record
// instead of signing the hashes it was handed (core 6.2).
func (e *Enforcer) Approve(p Pending) error {
	owner, err := e.owner()
	if err != nil {
		return err
	}
	opHash, err := jose.HashObject(map[string]any{
		"action": p.Action, "args": normalizeArgs(p.Args), "aud": e.Cfg.EnforcerID,
		"grant": p.Grant, "op_id": p.OpID, "resource": resourceName(p.Action, p.Args),
	})
	if err != nil || opHash != p.OpHash {
		return errors.New("the pending record does not match its operation hash; refusing to sign")
	}
	terms, err := jose.HashObject(normalizeArgs(p.Terms))
	if err != nil {
		return err
	}
	now := e.Now().Unix()
	jws, err := jose.Sign(owner, core.TypApproval, map[string]any{
		"ver": core.Version, "iat": now, "jti": randID("ap_"), "iss": jose.Thumbprint(owner.Public()),
		"aud": e.Cfg.EnforcerID, "grant": p.Grant, "op_hash": opHash, "terms": terms, "exp": now + 600,
	})
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(e.approvedPath(opHash)), 0o700); err != nil {
		return err
	}
	return os.WriteFile(e.approvedPath(opHash), []byte(jws+"\n"), 0o600)
}

// normalizeArgs turns JSON-decoded numbers (float64) back into int64 so the
// object hashes as it did when it was created.
func normalizeArgs(m map[string]any) map[string]any {
	out := map[string]any{}
	for k, v := range m {
		out[k] = normalizeValue(v)
	}
	return out
}

func normalizeValue(v any) any {
	switch t := v.(type) {
	case float64:
		return int64(t)
	case map[string]any:
		return normalizeArgs(t)
	case []any:
		out := make([]any, len(t))
		for i, e := range t {
			out[i] = normalizeValue(e)
		}
		return out
	}
	return v
}

// Receipts returns the stored receipt payloads, oldest first, after
// verifying every signature and the chain.
func (e *Enforcer) Receipts() ([]map[string]any, error) {
	var out []map[string]any
	err := e.Store.Update(func(s *core.State) error {
		for _, chain := range s.Receipts {
			prev := ""
			for _, jws := range chain {
				p, err := jose.Parse(jws, core.TypReceipt)
				if err != nil {
					return fmt.Errorf("a stored receipt is malformed: %w", err)
				}
				if err := p.Verify(e.Cfg.Signer.Public()); err != nil {
					return errors.New("a stored receipt has a bad signature")
				}
				if p.Payload["prev"] != prev {
					return errors.New("the receipt chain is broken: a receipt is missing or out of order")
				}
				prev = jose.Hash([]byte(jws))
				out = append(out, p.Payload)
			}
		}
		return nil
	})
	sort.SliceStable(out, func(i, j int) bool {
		a, _ := out[i]["iat"].(int64)
		b, _ := out[j]["iat"].(int64)
		return a < b
	})
	return out, err
}
