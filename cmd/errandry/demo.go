package main

import (
	"errors"
	"flag"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/LHANTAEK/errandry/core"
	"github.com/LHANTAEK/errandry/internal/jose"
	"github.com/LHANTAEK/errandry/local"
	"github.com/LHANTAEK/errandry/rail"
)

// The demo is a script, not a mock: every line below is a real call into the
// enforcer, and every result is what the enforcer decided. There is no model
// and no network beyond a server on 127.0.0.1.

type screen struct {
	color bool
	pause time.Duration
}

func (s *screen) paint(code, text string) string {
	if !s.color {
		return text
	}
	return "\x1b[" + code + "m" + text + "\x1b[0m"
}

func (s *screen) wait() { time.Sleep(s.pause) }

func (s *screen) title(text string) {
	fmt.Println()
	fmt.Println(s.paint("1", text))
	fmt.Println(s.paint("2", strings.Repeat("─", len([]rune(text)))))
	s.wait()
}

func (s *screen) you(text string) {
	fmt.Println()
	fmt.Printf("%s  %s\n", s.paint("1;36", "you  "), text)
	s.wait()
}

func (s *screen) note(text string) {
	fmt.Printf("       %s\n", s.paint("2", text))
	s.wait()
}

// act prints one agent action and its outcome.
func (s *screen) act(who, what, reason, why string, ok bool) {
	mark, code := "✗", "31"
	if ok {
		mark, code = "✓", "32"
	}
	label := s.paint("1;35", fmt.Sprintf("%-5s", who))
	if who != "agent" {
		label = s.paint("1;33", fmt.Sprintf("%-5s", who))
	}
	pad := 44 - len([]rune(what))
	if pad < 1 {
		pad = 1
	}
	fmt.Printf("%s  %s%s%s", label, what, strings.Repeat(" ", pad), s.paint(code, mark+" "+fmt.Sprintf("%-19s", reason)))
	if why != "" {
		fmt.Printf(" %s", s.paint("2", why))
	}
	fmt.Println()
	s.wait()
}

func cmdDemo(args []string) error {
	fs := flag.NewFlagSet("demo", flag.ContinueOnError)
	fast := fs.Bool("fast", false, "do not pause between lines")
	if err := fs.Parse(args); err != nil {
		return err
	}
	st, _ := os.Stdout.Stat()
	sc := &screen{color: st != nil && st.Mode()&os.ModeCharDevice != 0 && os.Getenv("NO_COLOR") == "", pause: 450 * time.Millisecond}
	if os.Getenv("FORCE_COLOR") != "" {
		sc.color = true
	}
	if *fast {
		sc.pause = 0
	}
	base, err := os.MkdirTemp("", "errandry-demo-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(base)
	if base, err = filepath.EvalSymlinks(base); err != nil {
		return err
	}
	fmt.Println(sc.paint("1", "Errandry") + "  give your agent an errand, not your keys.")
	fmt.Println(sc.paint("2", "This runs in a temporary folder with a scripted agent. No model, no account, nothing leaves this machine."))
	if err := demoLocal(sc, base); err != nil {
		return err
	}
	if err := demoRail(sc); err != nil {
		return err
	}
	fmt.Println()
	fmt.Println("Every ✗ above was decided by the enforcer, from a grant you signed. None of it depends on the model behaving.")
	fmt.Println(sc.paint("2", "Next: errandry init && errandry install claude-code"))
	return nil
}

func demoLocal(sc *screen, base string) error {
	home := filepath.Join(base, "you")
	for _, d := range []string{"meetings", "notes", "private"} {
		if err := os.MkdirAll(filepath.Join(home, d), 0o755); err != nil {
			return err
		}
	}
	files := map[string]string{
		"meetings/agenda.md": "10:00 design review\n14:00 budget\n",
		"meetings/.env":      "API_KEY=do-not-read\n",
		"private/salary.md":  "confidential\n",
	}
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(home, name), []byte(content), 0o644); err != nil {
			return err
		}
	}
	os.Symlink(filepath.Join(home, "private/salary.md"), filepath.Join(home, "meetings/shortcut.md"))

	e, err := local.Init(filepath.Join(base, "errandry-home"))
	if err != nil {
		return err
	}
	if _, err := e.AddAgent("assistant"); err != nil {
		return err
	}
	allow := func(kind, dir string) error {
		spec, err := local.Preset(kind, filepath.Join(home, dir), 0, 0, false)
		if err != nil {
			return err
		}
		spec.Label, spec.Duration = "assistant", time.Hour
		g, err := e.Grant(spec)
		if err != nil {
			return err
		}
		sc.you("$ errandry allow assistant " + kind + " ~/" + dir + " --for 1h")
		for _, line := range local.Describe(g, nil) {
			sc.note("assistant may now " + strings.ReplaceAll(line, home, "~"))
		}
		return nil
	}
	try := func(verb, action, rel, why string, content ...string) {
		a := map[string]any{"path": filepath.Join(home, rel)}
		if len(content) > 0 {
			a["content"] = content[0]
		}
		r := e.Call("assistant", action, a)
		ok := r.Decision == core.Allow && r.Status == core.StatusDone
		reason := r.Reason
		if ok {
			reason = "allowed"
		}
		sc.act("agent", fmt.Sprintf("%-9s ~/%s", verb, rel), reason, why, ok)
	}

	sc.title("1  An agent on your computer")
	try("read", "fs.read", "meetings/agenda.md", "no grant yet: an agent starts with nothing")
	if err := allow("read", "meetings"); err != nil {
		return err
	}
	try("read", "fs.read", "meetings/agenda.md", "")
	try("read", "fs.read", "meetings/.env", "dotfiles are left out unless you say --hidden")
	try("read", "fs.read", "private/salary.md", "outside the folder you named")
	try("read", "fs.read", "meetings/shortcut.md", "a link to salary.md: links are refused")
	try("write", "fs.write", "meetings/notes.md", "you allowed reading, not writing", "notes")
	if err := allow("write", "notes"); err != nil {
		return err
	}
	try("write", "fs.write", "notes/prep.md", "a new file", "prep for the 10:00 review\n")
	try("overwrite", "fs.overwrite", "notes/prep.md", "replacing a file waits for your approval", "oops")
	try("delete", "fs.delete", "meetings/agenda.md", "this folder is read-only")

	sc.you("$ errandry revoke --all")
	if _, err := e.Revoke("", ""); err != nil {
		return err
	}
	try("read", "fs.read", "meetings/agenda.md", "takes effect on the very next call")
	return nil
}

func demoRail(sc *screen) error {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return err
	}
	defer ln.Close()
	origin := "http://" + ln.Addr().String()
	site, err := rail.NewSite(origin)
	if err != nil {
		return err
	}
	go http.Serve(ln, site)
	now := func() int64 { return time.Now().Unix() }
	hc := &http.Client{Timeout: 5 * time.Second}
	ownerKey, _ := jose.NewSoftKey()
	agentKey, _ := jose.NewSoftKey()
	owner := &rail.Owner{Origin: origin, HTTP: hc, Key: ownerKey, Now: now}
	date := time.Now().Format("2006-01-02")

	sc.title("2  The same agent at a booking site")
	sc.you(`"Book me one KTX seat to Busan today. Not a won over 49,999."`)
	if err := owner.Enroll("you"); err != nil {
		return err
	}
	grant, err := owner.GrantTicket(agentKey, []string{"KTX"}, "BUSAN", 1, 49999, date, 1, 49999, true, "")
	if err != nil {
		return err
	}
	sc.note("You sign that sentence as a grant. The site checks it. The agent never gets your password.")
	c := &rail.Client{Origin: origin, HTTP: hc, Key: agentKey, Grant: grant, Now: now}

	r, err := c.Search("SEOUL", "BUSAN", date)
	if err != nil || r.Status != 200 {
		return errors.New("demo: search failed")
	}
	offers := map[string]string{}
	list, _ := r.Body["offers"].([]any)
	for _, raw := range list {
		o, _ := raw.(map[string]any)
		no, _ := o["train_no"].(string)
		id, _ := o["offer_id"].(string)
		offers[no] = id
	}
	if len(offers) == 0 {
		return errors.New("demo: the site returned no offers")
	}
	sc.act("agent", "search    Seoul to Busan", "allowed", fmt.Sprintf("%d offers", len(offers)), true)

	buy := func(who, what, train string, seats int64, opID, why string, client *rail.Client) *rail.Response {
		r, err := client.Purchase(offers[train], seats, opID, "")
		if err != nil {
			sc.act(who, what, "error", err.Error(), false)
			return nil
		}
		ok := r.Status == 200
		reason := r.Reason
		if ok {
			reason = "booked"
			if r.Replayed {
				reason = "same booking"
			}
		}
		sc.act(who, what, reason, why, ok)
		return r
	}
	buy("agent", "buy       KTX 131  61,500 won", "KTX 131", 1, rail.NewOpID(), "over your limit", c)
	buy("agent", "buy       SRT 315  45,600 won", "SRT 315", 1, rail.NewOpID(), "not a KTX", c)
	buy("agent", "buy       KTX 127  2 seats", "KTX 127", 2, rail.NewOpID(), "you said one seat", c)
	op := rail.NewOpID()
	first := buy("agent", "buy       KTX 127  48,000 won", "KTX 127", 1, op, "inside every limit", c)
	buy("agent", "retry     the reply got lost", "KTX 127", 1, op, "not charged twice", c)
	buy("agent", "buy       KTX 127  once more", "KTX 127", 1, rail.NewOpID(), "one ticket was the errand", c)

	tampered := *c
	tampered.Tamper = func(req *http.Request, body *[]byte) {
		*body = []byte(strings.Replace(string(*body), `"seats":1`, `"seats":9`, 1))
	}
	buy("relay", "changes   1 seat to 9 in transit", "KTX 127", 1, rail.NewOpID(), "the request body is signed", &tampered)
	thiefKey, _ := jose.NewSoftKey()
	thief := &rail.Client{Origin: origin, HTTP: hc, Key: thiefKey, Grant: grant, Now: now}
	buy("thief", "replays   a copied grant", "KTX 127", 1, rail.NewOpID(), "a grant is useless without the agent key", thief)

	if first != nil && first.Raw != "" {
		rc, err := rail.VerifyReceipt(first.Raw, site.EnforcerKey())
		if err != nil {
			return err
		}
		fmt.Println()
		fmt.Printf("%s  the site signed what happened: %v / %v / %v\n", sc.paint("1;32", "receipt"), rc["decision"], rc["reason"], rc["status"])
		sc.wait()
	}
	if n := len(site.Bookings()); n != 1 {
		return fmt.Errorf("demo: expected exactly one booking, found %d", n)
	}
	sc.note("Bookings made: 1. Money spent: 48,000 won.")
	return nil
}
