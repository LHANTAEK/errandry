package local

import (
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/LHANTAEK/errandry/core"
)

// Scenario tests of the local binding (local-binding 8).

type fixture struct {
	t    *testing.T
	e    *Enforcer
	root string // the directory with test files
}

func setup(t *testing.T) *fixture {
	t.Helper()
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	e, err := Init(filepath.Join(base, "home"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.AddAgent("agent"); err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(base, "work")
	for _, d := range []string{"notes", "notes/sub", "private"} {
		os.MkdirAll(filepath.Join(root, d), 0o755)
	}
	write := func(rel, content string) {
		if err := os.WriteFile(filepath.Join(root, rel), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("notes/agenda.md", "agenda")
	write("notes/sub/deep.md", "deep")
	write("notes/.env", "SECRET=1")
	write("private/salary.md", "salary")
	os.Symlink(filepath.Join(root, "private/salary.md"), filepath.Join(root, "notes/link.md"))
	os.Symlink(filepath.Join(root, "private"), filepath.Join(root, "notes/linkdir"))
	os.Link(filepath.Join(root, "private/salary.md"), filepath.Join(root, "notes/hard.md"))
	return &fixture{t: t, e: e, root: root}
}

func (f *fixture) allow(kind, rel string, overwrite, del int64) {
	f.t.Helper()
	spec, err := Preset(kind, filepath.Join(f.root, rel), overwrite, del, false)
	if err != nil {
		f.t.Fatal(err)
	}
	spec.Label, spec.Duration = "agent", time.Hour
	if _, err := f.e.Grant(spec); err != nil {
		f.t.Fatal(err)
	}
}

func (f *fixture) call(action, rel string, content ...string) CallResult {
	args := map[string]any{"path": filepath.Join(f.root, rel)}
	if len(content) > 0 {
		args["content"] = content[0]
	}
	return f.e.Call("agent", action, args)
}

func expect(t *testing.T, r CallResult, decision, reason string) {
	t.Helper()
	if r.Decision != decision || r.Reason != reason {
		t.Fatalf("got %s/%s (%s), want %s/%s", r.Decision, r.Reason, r.Output, decision, reason)
	}
}

func TestNothingWithoutGrant(t *testing.T) {
	f := setup(t)
	expect(t, f.call("fs.read", "notes/agenda.md"), core.Deny, core.RNoPermission)
}

func TestReadGrantBoundaries(t *testing.T) {
	f := setup(t)
	f.allow("read", "notes", 0, 0)

	r := f.call("fs.read", "notes/agenda.md")
	expect(t, r, core.Allow, core.ROK)
	if r.Output != "agenda" {
		t.Fatalf("output %q", r.Output)
	}
	expect(t, f.call("fs.read", "notes/sub/deep.md"), core.Allow, core.ROK)

	// Outside the folder, through "..", through links, dotfiles, writes.
	expect(t, f.call("fs.read", "private/salary.md"), core.Deny, core.RNoPermission)
	dotdot := f.e.Call("agent", "fs.read", map[string]any{"path": f.root + "/notes/../private/salary.md"})
	expect(t, dotdot, core.Deny, core.RMalformed)
	expect(t, f.call("fs.read", "notes/link.md"), core.Deny, core.RNoPermission)
	expect(t, f.call("fs.read", "notes/linkdir/salary.md"), core.Deny, core.RNoPermission)
	expect(t, f.call("fs.read", "notes/hard.md"), core.Deny, core.RNoPermission)
	expect(t, f.call("fs.read", "notes/.env"), core.Deny, core.RConstraintFailed)
	expect(t, f.call("fs.write", "notes/new.md", "x"), core.Deny, core.RNoPermission)
	expect(t, f.call("fs.delete", "notes/agenda.md"), core.Deny, core.RNoPermission)
	// A read grant gives the hook path nothing more either.
	expect(t, f.e.Check("agent", "fs.overwrite", map[string]any{"path": filepath.Join(f.root, "notes/agenda.md"), "content": ""}), core.Deny, core.RNoPermission)

	// A sibling whose name starts with the granted folder's name.
	os.MkdirAll(filepath.Join(f.root, "notes-old"), 0o755)
	os.WriteFile(filepath.Join(f.root, "notes-old/x.md"), []byte("x"), 0o644)
	expect(t, f.call("fs.read", "notes-old/x.md"), core.Deny, core.RNoPermission)
}

func TestWriteCreatesButDoesNotReplace(t *testing.T) {
	f := setup(t)
	f.allow("write", "notes", 0, 0)
	expect(t, f.call("fs.write", "notes/prep.md", "first"), core.Allow, core.ROK)
	// The file exists now: fs.write refuses, and fs.overwrite needs the owner.
	r := f.call("fs.write", "notes/prep.md", "second")
	if r.Status != core.StatusFailed {
		t.Fatalf("creating over an existing file must fail, got %+v", r)
	}
	expect(t, f.call("fs.overwrite", "notes/prep.md", "second"), core.ApprovalRequired, core.RApprovalRequired)
	b, _ := os.ReadFile(filepath.Join(f.root, "notes/prep.md"))
	if string(b) != "first" {
		t.Fatalf("file was changed: %q", b)
	}
}

func TestDeleteAllowanceUnderConcurrency(t *testing.T) {
	f := setup(t)
	f.allow("write", "notes", 0, 1) // exactly one delete
	for _, n := range []string{"a", "b", "c", "d", "e", "f"} {
		os.WriteFile(filepath.Join(f.root, "notes", n+".md"), []byte(n), 0o644)
	}
	// Six adapter processes, each with its own Enforcer on the same home.
	var wg sync.WaitGroup
	results := make([]CallResult, 6)
	for i, n := range []string{"a", "b", "c", "d", "e", "f"} {
		wg.Add(1)
		go func(i int, n string) {
			defer wg.Done()
			e, err := Open(f.e.Home)
			if err != nil {
				return
			}
			results[i] = e.Call("agent", "fs.delete", map[string]any{"path": filepath.Join(f.root, "notes", n+".md")})
		}(i, n)
	}
	wg.Wait()
	allowed := 0
	for _, r := range results {
		if r.Decision == core.Allow {
			allowed++
		} else if r.Reason != core.RAllowanceExceeded {
			t.Fatalf("unexpected result %+v", r)
		}
	}
	left, _ := filepath.Glob(filepath.Join(f.root, "notes", "?.md"))
	if allowed != 1 || len(left) != 5 {
		t.Fatalf("an allowance of one delete: %d allowed, %d files left", allowed, len(left))
	}
}

func TestOverwriteNeedsApprovalAndRunsOnce(t *testing.T) {
	f := setup(t)
	// A plain write grant: replacing is allowed in principle, each time only
	// with the owner's approval.
	f.allow("write", "notes", 0, 0)
	r := f.call("fs.overwrite", "notes/agenda.md", "changed")
	expect(t, r, core.ApprovalRequired, core.RApprovalRequired)
	pending := f.e.PendingApprovals()
	if len(pending) != 1 {
		t.Fatalf("pending = %d", len(pending))
	}
	// Still unchanged, and asking again does not help.
	expect(t, f.call("fs.overwrite", "notes/agenda.md", "changed"), core.ApprovalRequired, core.RApprovalRequired)
	if err := f.e.Approve(pending[0]); err != nil {
		t.Fatal(err)
	}
	// The approval is for that exact operation: other content is another operation.
	expect(t, f.call("fs.overwrite", "notes/agenda.md", "something else"), core.ApprovalRequired, core.RApprovalRequired)
	expect(t, f.call("fs.overwrite", "notes/agenda.md", "changed"), core.Allow, core.ROK)
	b, _ := os.ReadFile(filepath.Join(f.root, "notes/agenda.md"))
	if string(b) != "changed" {
		t.Fatalf("content %q", b)
	}
	// The approval is spent.
	expect(t, f.call("fs.overwrite", "notes/agenda.md", "changed"), core.ApprovalRequired, core.RApprovalRequired)
}

func TestRevokeIsSeenByAnotherProcess(t *testing.T) {
	f := setup(t)
	f.allow("read", "notes", 0, 0)
	other, err := Open(f.e.Home)
	if err != nil {
		t.Fatal(err)
	}
	expect(t, other.Call("agent", "fs.read", map[string]any{"path": filepath.Join(f.root, "notes/agenda.md")}), core.Allow, core.ROK)
	if n, err := f.e.Revoke("", ""); err != nil || n != 1 {
		t.Fatalf("revoke: %d %v", n, err)
	}
	expect(t, other.Call("agent", "fs.read", map[string]any{"path": filepath.Join(f.root, "notes/agenda.md")}), core.Deny, core.RRevoked)
}

func TestExpiry(t *testing.T) {
	f := setup(t)
	f.allow("read", "notes", 0, 0)
	f.e.Now = func() time.Time { return time.Now().Add(2 * time.Hour) }
	expect(t, f.call("fs.read", "notes/agenda.md"), core.Deny, core.RExpired)
}

func TestLostStateDenies(t *testing.T) {
	f := setup(t)
	f.allow("read", "notes", 0, 0)
	if err := os.Remove(filepath.Join(f.e.Home, "state.json")); err != nil {
		t.Fatal(err)
	}
	expect(t, f.call("fs.read", "notes/agenda.md"), core.Deny, core.RStateUnavailable)
}

func TestReceiptsAreChainedAndVerified(t *testing.T) {
	f := setup(t)
	f.allow("read", "notes", 0, 0)
	f.call("fs.read", "notes/agenda.md")
	f.call("fs.read", "notes/.env")
	f.call("fs.read", "private/salary.md") // no grant covers it: no authenticated invocation, no receipt
	rs, err := f.e.Receipts()
	if err != nil {
		t.Fatal(err)
	}
	if len(rs) != 2 || rs[0]["decision"] != "allow" || rs[1]["reason"] != core.RConstraintFailed {
		t.Fatalf("receipts: %v", rs)
	}
}

func TestCalendarTodayOnly(t *testing.T) {
	f := setup(t)
	cal := filepath.Join(f.root, "cal")
	os.MkdirAll(cal, 0o755)
	now := time.Now()
	day := now.Format("20060102")
	ics := "BEGIN:VCALENDAR\nBEGIN:VEVENT\nDTSTART:" + day + "T100000\nDTEND:" + day + "T110000\nSUMMARY:Design review\nLOCATION:Room 4\nEND:VEVENT\nEND:VCALENDAR\n"
	os.WriteFile(filepath.Join(cal, "Work.ics"), []byte(ics), 0o644)
	f.e.SetCalendarDir(cal)
	spec, _ := Preset("calendar", "today", 0, 0, false)
	spec.Label = "agent"
	if _, err := f.e.Grant(spec); err != nil {
		t.Fatal(err)
	}
	r := f.e.Call("agent", "calendar.read", map[string]any{"calendar": "Work", "date": now.Format("2006-01-02")})
	expect(t, r, core.Allow, core.ROK)
	if r.Output != "10:00-11:00  Design review  (Room 4)" {
		t.Fatalf("output %q", r.Output)
	}
	tomorrow := now.AddDate(0, 0, 1).Format("2006-01-02")
	expect(t, f.e.Call("agent", "calendar.read", map[string]any{"calendar": "Work", "date": tomorrow}), core.Deny, core.RConstraintFailed)
}

func TestHookRecordsUnknownOutcome(t *testing.T) {
	f := setup(t)
	f.allow("read", "notes", 0, 0)
	r := f.e.Check("agent", "fs.read", map[string]any{"path": filepath.Join(f.root, "notes/agenda.md")})
	expect(t, r, core.Allow, core.ROK)
	if r.Status != core.StatusUnknown {
		t.Fatalf("the hook does not see the outcome, so the status must be unknown, got %s", r.Status)
	}
}

func TestAbandonedReservationBecomesUnknown(t *testing.T) {
	f := setup(t)
	f.allow("write", "notes", 0, 1)
	// Simulate a process that reserved a delete and then died: decide
	// without executing or finishing.
	path := filepath.Join(f.root, "notes/agenda.md")
	stuck := f.e.Now()
	f.e.Now = func() time.Time { return stuck }
	// Reserve by hand through the core, as a crashed adapter would have.
	res := reserveOnly(t, f.e, "agent", "fs.delete", map[string]any{"path": path})
	if res.Decision != core.Allow || res.Status != core.StatusReserved {
		t.Fatalf("reserve: %+v", res)
	}
	// Three minutes later another process makes a call. The stale
	// reservation is closed as unknown and its charge is kept.
	f.e.Now = func() time.Time { return stuck.Add(3 * time.Minute) }
	os.WriteFile(filepath.Join(f.root, "notes/other.md"), []byte("x"), 0o644)
	expect(t, f.call("fs.delete", "notes/other.md"), core.Deny, core.RAllowanceExceeded)
	rs, err := f.e.Receipts()
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, r := range rs {
		if r["status"] == core.StatusUnknown {
			found = true
		}
	}
	if !found {
		t.Fatal("no receipt with status unknown for the abandoned reservation")
	}
}
