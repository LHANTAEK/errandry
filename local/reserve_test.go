package local

import (
	"path/filepath"
	"testing"

	"github.com/LHANTAEK/errandry/core"
	"github.com/LHANTAEK/errandry/internal/jose"
	"github.com/LHANTAEK/errandry/internal/keys"
)

// reserveOnly runs the decision for one operation and stops after the
// reservation is committed, as an adapter that crashed would have.
func reserveOnly(t *testing.T, e *Enforcer, label, action string, args map[string]any) core.Result {
	t.Helper()
	agent, err := keys.Load(filepath.Join(e.Home, "agents", label+".key"))
	if err != nil {
		t.Fatal(err)
	}
	live, err := e.Live(label)
	if err != nil || len(live) == 0 {
		t.Fatalf("no live grant: %v", err)
	}
	g := live[0].Grant
	now := e.Now()
	inJWS, err := jose.Sign(agent, core.TypInvocation, map[string]any{
		"ver": core.Version, "iat": now.Unix(), "iss": g.Iss, "grant": g.Hash, "op_id": randID("op_"),
		"aud": e.Cfg.EnforcerID, "resource": resourceName(action, args), "action": action, "args": args,
		"channel": map[string]any{"kind": "local", "adapter": label, "session": ""},
	})
	if err != nil {
		t.Fatal(err)
	}
	var res core.Result
	err = e.Store.Update(func(s *core.State) error {
		res = core.Decide(s, e.Cfg, core.Request{
			Invocation:   inJWS,
			CheckChannel: func(*core.Invocation) bool { return true },
			Resolve: func(in *core.Invocation, g *core.Grant) (*core.Operation, string) {
				p, why := prepareFS(in, g)
				if why != "" {
					return nil, why
				}
				p.done()
				return p.op, ""
			},
		}, now.Unix())
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return res
}
