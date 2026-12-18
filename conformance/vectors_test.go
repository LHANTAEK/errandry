// Package conformance runs the Core 0.1 vectors against the reference engine.
package conformance

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/LHANTAEK/errandry/core"
	"github.com/LHANTAEK/errandry/internal/jose"
)

type vecOp struct {
	Resource  string           `json:"resource"`
	Facts     map[string]any   `json:"facts"`
	Effects   []string         `json:"effects"`
	Charges   map[string]int64 `json:"charges"`
	MoneyUnit string           `json:"money_unit"`
}

type vecExpect struct {
	Decision string `json:"decision"`
	Reason   string `json:"reason"`
	Status   string `json:"status"`
	Replayed bool   `json:"replayed"`
	Selected string `json:"selected"`
}

type vecStep struct {
	Kind          string     `json:"kind"`
	Now           int64      `json:"now"`
	Grant         string     `json:"grant"`
	Invocation    string     `json:"invocation"`
	Approval      string     `json:"approval"`
	ChannelOK     *bool      `json:"channel_ok"`
	Operation     *vecOp     `json:"operation"`
	ResolveReason string     `json:"resolve_reason"`
	Outcome       string     `json:"outcome"`
	Refund        bool       `json:"refund"`
	Revocation    string     `json:"revocation"`
	Iss           string     `json:"iss"`
	Jti           string     `json:"jti"`
	AllAt         *int64     `json:"all_at"`
	Expect        *vecExpect `json:"expect"`
}

type vec struct {
	ID     string `json:"id"`
	Title  string `json:"title"`
	Config struct {
		EnforcerID  string            `json:"enforcer_id"`
		MaxSkew     int64             `json:"max_skew"`
		Actions     map[string]string `json:"actions"`
		Special     map[string]string `json:"special"`
		EnforcerKey map[string]string `json:"enforcer_key"`
	} `json:"config"`
	Enroll map[string]struct {
		JWK      map[string]any `json:"jwk"`
		Patterns []string       `json:"patterns"`
	} `json:"enroll"`
	Steps []vecStep `json:"steps"`
}

func factsOf(in map[string]any) map[string]any {
	out := map[string]any{}
	for k, v := range in {
		if f, ok := v.(float64); ok {
			out[k] = int64(f)
		} else {
			out[k] = v
		}
	}
	return out
}

func TestVectors(t *testing.T) {
	files, err := filepath.Glob("vectors/*.json")
	if err != nil || len(files) == 0 {
		t.Fatalf("no vectors found: %v", err)
	}
	for _, f := range files {
		data, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		var v vec
		if err := json.Unmarshal(data, &v); err != nil {
			t.Fatalf("%s: %v", f, err)
		}
		t.Run(v.ID, func(t *testing.T) { runVector(t, &v) })
	}
}

func runVector(t *testing.T, v *vec) {
	d, _ := base64.RawURLEncoding.DecodeString(v.Config.EnforcerKey["d"])
	priv, err := ecdsa.ParseRawPrivateKey(elliptic.P256(), d)
	if err != nil {
		t.Fatal(err)
	}
	cfg := &core.Config{EnforcerID: v.Config.EnforcerID, MaxSkew: v.Config.MaxSkew,
		Actions: v.Config.Actions, Special: v.Config.Special, Signer: &jose.SoftKey{Priv: priv}}
	st := core.NewState()
	for iss, e := range v.Enroll {
		st.Enroll[iss] = core.Enrolled{JWK: e.JWK, Patterns: e.Patterns}
	}
	for i, s := range v.Steps {
		var got core.Result
		switch s.Kind {
		case "activate":
			got = core.Activate(st, cfg, s.Grant, s.Now)
		case "revoke":
			got = core.Revoke(st, cfg, s.Revocation, s.Now)
		case "revoke_local":
			if s.AllAt != nil {
				st.RevokeAll(s.Iss, *s.AllAt)
			} else {
				st.RevokeOne(s.Iss, s.Jti)
			}
			continue
		case "unenroll":
			st.Unenroll(s.Iss, s.Now)
			continue
		case "enroll":
			e := v.Enroll[s.Iss]
			st.Enroll[s.Iss] = core.Enrolled{JWK: e.JWK, Patterns: e.Patterns}
			continue
		case "invoke":
			req := core.Request{Invocation: s.Invocation, Approval: s.Approval,
				CheckChannel: func(*core.Invocation) bool { return s.ChannelOK != nil && *s.ChannelOK },
				Resolve: func(*core.Invocation, *core.Grant) (*core.Operation, string) {
					if s.ResolveReason != "" {
						return nil, s.ResolveReason
					}
					o := s.Operation
					return &core.Operation{Resource: o.Resource, Facts: factsOf(o.Facts), Effects: o.Effects,
						Charges: o.Charges, MoneyUnit: o.MoneyUnit}, ""
				}}
			got = core.Decide(st, cfg, req, s.Now)
			if got.Decision == core.Allow && !got.Replayed && s.Outcome != "none" {
				in, _ := core.ParseInvocation(s.Invocation)
				sel := got.Selected
				got = core.Finish(st, cfg, got, in, s.Outcome, s.Refund, s.Now)
				got.Selected = sel
			}
		default:
			t.Fatalf("step %d: unknown kind %q", i, s.Kind)
		}
		e := s.Expect
		if e == nil {
			continue
		}
		if got.Decision != e.Decision || got.Reason != e.Reason {
			t.Fatalf("step %d (%s): got %s/%s, want %s/%s", i, s.Kind, got.Decision, got.Reason, e.Decision, e.Reason)
		}
		if s.Kind != "invoke" {
			continue
		}
		if got.Status != e.Status || got.Replayed != e.Replayed {
			t.Fatalf("step %d: got status %s replayed %v, want %s %v", i, got.Status, got.Replayed, e.Status, e.Replayed)
		}
		if e.Selected != "" && got.Selected != e.Selected {
			t.Fatalf("step %d: selected %q, want %q", i, got.Selected, e.Selected)
		}
	}
}
