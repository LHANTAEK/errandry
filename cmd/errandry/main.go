// Command errandry is the owner tool and the adapter of the Errandry local
// binding, in one binary.
package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/LHANTAEK/errandry/core"
	"github.com/LHANTAEK/errandry/local"
	"github.com/LHANTAEK/errandry/mcp"
)

const usage = `errandry: give your agent an errand, not your keys.

Owner commands
  errandry init                                 create your keys and an empty state
  errandry install <agent>                      add an agent (claude-code, codex, gemini, hermes, ...)
  errandry allow <agent> read <folder>          let it list and read a folder
  errandry allow <agent> write <folder>         also let it create new files there
  errandry allow <agent> calendar today|week    let it read calendar events
      --for 2h        how long the grant lasts (default 8h, at most 30 days)
      --overwrite N   with write: allow replacing existing files, N times
      --delete N      with write: allow deleting files, N times
      --hidden        include dotfiles (off by default)
  errandry status [agent]                       what each agent may do right now
  errandry approve                              review operations that wait for you
  errandry revoke <agent> | <grant-id> | --all  stop grants now
  errandry log [-n 20]                          signed receipts of what happened
  errandry calendar-source <folder>             where .ics files are read from

Adapter commands (run by the agent host, not by you)
  errandry mcp --agent <agent>                  MCP server over stdio
  errandry hook --agent <agent>                 pre-tool-use hook (reads JSON on stdin)

Try it without installing anything
  errandry demo                                 a 60-second scripted walk-through

Environment: ERRANDRY_HOME (default ~/.errandry)
`

func main() {
	if len(os.Args) < 2 {
		fmt.Print(usage)
		return
	}
	cmd, args := os.Args[1], os.Args[2:]
	var err error
	switch cmd {
	case "init":
		err = cmdInit()
	case "install":
		err = cmdInstall(args)
	case "allow":
		err = cmdAllow(args)
	case "status":
		err = cmdStatus(args)
	case "approve":
		err = cmdApprove()
	case "revoke":
		err = cmdRevoke(args)
	case "log":
		err = cmdLog(args)
	case "calendar-source":
		err = cmdCalendarSource(args)
	case "mcp":
		err = cmdMCP(args)
	case "hook":
		err = cmdHook(args)
	case "demo":
		err = cmdDemo(args)
	case "version", "--version":
		fmt.Println("errandry", core.Version)
	case "help", "-h", "--help":
		fmt.Print(usage)
	default:
		err = fmt.Errorf("unknown command %q. Run errandry help", cmd)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "errandry:", err)
		os.Exit(1)
	}
}

func open() (*local.Enforcer, error) { return local.Open(local.DefaultHome()) }

func cmdInit() error {
	home := local.DefaultHome()
	if _, err := local.Init(home); err != nil {
		return err
	}
	fmt.Printf("Created %s\n", home)
	fmt.Println("  owner key     software file (hardware-held keys are planned; see docs/protection-tiers.md)")
	fmt.Println("  state         empty")
	fmt.Println("\nNext: errandry install claude-code")
	return nil
}

var hostCommands = map[string]string{
	"claude-code": "claude mcp add --scope user errandry -- errandry mcp --agent claude-code",
	"codex":       "codex mcp add errandry -- errandry mcp --agent codex",
	"gemini":      "gemini mcp add -s user errandry errandry mcp --agent gemini",
	"hermes":      "hermes mcp add errandry --command errandry --args mcp --args --agent --args hermes",
	"opencode":    "opencode mcp add errandry --global -- errandry mcp --agent opencode",
	"goose":       `goose session --with-extension "errandry mcp --agent goose"`,
}

func cmdInstall(args []string) error {
	if len(args) != 1 {
		return errors.New("usage: errandry install <agent>")
	}
	e, err := open()
	if err != nil {
		return err
	}
	label := args[0]
	if _, err := e.AddAgent(label); err != nil {
		if errors.Is(err, os.ErrExist) {
			return fmt.Errorf("agent %q is already installed", label)
		}
		return err
	}
	fmt.Printf("Added agent %q with its own key. It can do nothing until you allow something.\n\n", label)
	if c, ok := hostCommands[label]; ok {
		fmt.Printf("Connect it (run this yourself):\n  %s\n\n", c)
	} else {
		fmt.Printf("Connect it: register this command as a stdio MCP server in your agent:\n  errandry mcp --agent %s\n\n", label)
	}
	fmt.Printf("Then: errandry allow %s read ~/Documents/some-folder --for 2h\n", label)
	return nil
}

func cmdAllow(args []string) error {
	if len(args) < 2 {
		return errors.New("usage: errandry allow <agent> read|write|calendar <target> [--for 2h]")
	}
	label, kind := args[0], args[1]
	fs := flag.NewFlagSet("allow", flag.ContinueOnError)
	dur := fs.Duration("for", 8*time.Hour, "how long the grant lasts")
	overwrite := fs.Int64("overwrite", 0, "allow replacing existing files, N times")
	del := fs.Int64("delete", 0, "allow deleting files, N times")
	hidden := fs.Bool("hidden", false, "include dotfiles")
	// Accept the target before or after the flags.
	var target string
	rest := args[2:]
	if len(rest) > 0 && !strings.HasPrefix(rest[0], "-") {
		target, rest = rest[0], rest[1:]
	}
	if err := fs.Parse(rest); err != nil {
		return err
	}
	if target == "" && fs.NArg() > 0 {
		target = fs.Arg(0)
	}
	if target == "" && kind != "calendar" {
		return errors.New("which folder? usage: errandry allow <agent> " + kind + " <folder>")
	}
	e, err := open()
	if err != nil {
		return err
	}
	spec, err := local.Preset(kind, target, *overwrite, *del, *hidden)
	if err != nil {
		return err
	}
	spec.Label, spec.Duration = label, *dur
	g, err := e.Grant(spec)
	if err != nil {
		return err
	}
	fmt.Printf("%s may now, for %s:\n", label, local.TimeLeft(g, e.Now()))
	for _, line := range local.Describe(g, nil) {
		fmt.Println("  -", line)
	}
	fmt.Printf("grant %s   stop it with: errandry revoke %s\n", g.Jti[:10], g.Jti[:10])
	return nil
}

func cmdStatus(args []string) error {
	e, err := open()
	if err != nil {
		return err
	}
	labels := e.Agents()
	if len(args) == 1 {
		labels = []string{args[0]}
	}
	if len(labels) == 0 {
		fmt.Println("No agents yet. Run: errandry install claude-code")
		return nil
	}
	for _, l := range labels {
		fmt.Printf("%s\n", l)
		for _, line := range strings.Split(mcp.Status(e, l), "\n") {
			fmt.Println("  " + line)
		}
	}
	if n := len(e.PendingApprovals()); n > 0 {
		fmt.Printf("\n%d operation(s) wait for your approval: errandry approve\n", n)
	}
	fmt.Println("\nprotection: GUARDED for every path above")
	fmt.Println("  Errandry decides every call an agent makes through it. A program running as you,")
	fmt.Println("  including an agent with an unrestricted shell, can reach the same files another way")
	fmt.Println("  and can read the key files in " + e.Home + ". See docs/protection-tiers.md.")
	fmt.Println("owner key: software file")
	return nil
}

// printable makes text from an agent safe to show on a terminal: control
// characters, including escape sequences, are replaced.
func printable(s string, max int) string {
	var b strings.Builder
	for i, r := range s {
		if i >= max {
			b.WriteString(" ...")
			break
		}
		if r == '\n' {
			b.WriteString("\n       | ")
		} else if r < 0x20 || r == 0x7f {
			b.WriteRune('?')
		} else {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// describePending renders everything the owner is about to approve: the
// action, the target, the full terms the enforcer computed, and for a
// replacement the new content.
func describePending(p local.Pending) string {
	path, _ := p.Args["path"].(string)
	var b strings.Builder
	switch p.Action {
	case "fs.overwrite":
		content, _ := p.Args["content"].(string)
		fmt.Fprintf(&b, "replace the content of %s\n", printable(path, 4096))
		fmt.Fprintf(&b, "  new content (%d bytes):\n       | %s\n", len(content), printable(content, 600))
	case "fs.delete":
		fmt.Fprintf(&b, "delete %s\n", printable(path, 4096))
	default:
		a, _ := json.Marshal(p.Args)
		fmt.Fprintf(&b, "%s %s\n", p.Action, printable(string(a), 600))
	}
	t, _ := json.Marshal(p.Terms)
	fmt.Fprintf(&b, "  terms: %s", printable(string(t), 2000))
	return b.String()
}

func cmdApprove() error {
	e, err := open()
	if err != nil {
		return err
	}
	pending := e.PendingApprovals()
	if len(pending) == 0 {
		fmt.Println("Nothing is waiting for you.")
		return nil
	}
	// Approval is a decision by a person. Refuse when no terminal is attached,
	// so a script cannot answer for the owner.
	if st, err := os.Stdin.Stat(); err != nil || st.Mode()&os.ModeCharDevice == 0 {
		return errors.New("approve needs a terminal: run it yourself, interactively")
	}
	in := bufio.NewReader(os.Stdin)
	for _, p := range pending {
		fmt.Printf("\n%s wants to: %s\n", p.Label, describePending(p))
		fmt.Print("Approve this one operation? [y/N] ")
		line, _ := in.ReadString('\n')
		if strings.ToLower(strings.TrimSpace(line)) != "y" {
			fmt.Println("  left pending")
			continue
		}
		if err := e.Approve(p); err != nil {
			return err
		}
		fmt.Println("  approved for 10 minutes. The agent can try again.")
	}
	return nil
}

func cmdRevoke(args []string) error {
	if len(args) != 1 {
		return errors.New("usage: errandry revoke <agent> | <grant-id> | --all")
	}
	e, err := open()
	if err != nil {
		return err
	}
	var n int
	switch {
	case args[0] == "--all":
		n, err = e.Revoke("", "")
	case strings.HasPrefix(args[0], "g_"):
		n, err = e.Revoke("", args[0])
	default:
		n, err = e.Revoke(args[0], "")
	}
	if err != nil {
		return err
	}
	fmt.Printf("Revoked %d grant(s). The next call is refused.\n", n)
	return nil
}

func cmdLog(args []string) error {
	fs := flag.NewFlagSet("log", flag.ContinueOnError)
	n := fs.Int("n", 20, "how many receipts to show")
	if err := fs.Parse(args); err != nil {
		return err
	}
	e, err := open()
	if err != nil {
		return err
	}
	receipts, err := e.Receipts()
	if err != nil {
		return err
	}
	if *n > 0 && len(receipts) > *n {
		receipts = receipts[len(receipts)-*n:]
	}
	for _, r := range receipts {
		iat, _ := r["iat"].(int64)
		op, _ := r["op_id"].(string)
		if len(op) > 9 {
			op = op[:9]
		}
		fmt.Printf("%s  %-17s %-22s %-7s op %s\n", time.Unix(iat, 0).Format("01-02 15:04:05"), r["decision"], r["reason"], r["status"], op)
	}
	fmt.Printf("%d receipt(s) shown. Every signature and the chain were verified.\n", len(receipts))
	return nil
}

func cmdCalendarSource(args []string) error {
	if len(args) != 1 {
		return errors.New("usage: errandry calendar-source <folder with .ics files>")
	}
	e, err := open()
	if err != nil {
		return err
	}
	dir, err := filepath.Abs(args[0])
	if err != nil {
		return err
	}
	if st, err := os.Stat(dir); err != nil || !st.IsDir() {
		return fmt.Errorf("%s is not a folder", dir)
	}
	return e.SetCalendarDir(dir)
}

func agentFlag(name string, args []string) (string, error) {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	label := fs.String("agent", "", "the agent label this adapter serves")
	if err := fs.Parse(args); err != nil {
		return "", err
	}
	if *label == "" {
		return "", fmt.Errorf("usage: errandry %s --agent <agent>", name)
	}
	return *label, nil
}

func cmdMCP(args []string) error {
	label, err := agentFlag("mcp", args)
	if err != nil {
		return err
	}
	e, err := open()
	if err != nil {
		return err
	}
	return mcp.Serve(e, label, os.Stdin, os.Stdout)
}

// cmdHook implements the pre-tool-use hook contract that Claude Code defined
// and other hosts accept: tool call JSON on stdin, a permission decision on
// stdout. Tools that do not map to a profile action get no answer, which
// leaves the host's own permission flow in charge.
func cmdHook(args []string) error {
	label, err := agentFlag("hook", args)
	if err != nil {
		return err
	}
	raw, err := io.ReadAll(io.LimitReader(os.Stdin, 1<<22))
	if err != nil {
		return err
	}
	var call struct {
		ToolName  string         `json:"tool_name"`
		ToolInput map[string]any `json:"tool_input"`
	}
	if err := json.Unmarshal(raw, &call); err != nil {
		return err
	}
	path, _ := call.ToolInput["file_path"].(string)
	var action string
	switch call.ToolName {
	case "Read":
		action = "fs.read"
	case "Write":
		action = "fs.write"
		if _, err := os.Lstat(path); err == nil {
			action = "fs.overwrite"
		}
	case "Edit", "MultiEdit", "NotebookEdit":
		action = "fs.overwrite"
	default:
		return nil // not covered: UNPROTECTED by Errandry
	}
	e, err := open()
	decision, reason := "deny", "state_unavailable: Errandry could not start"
	if err == nil {
		a := map[string]any{"path": path}
		if action != "fs.read" {
			// Write carries its content. An edit does not: the hook sees a
			// diff, not the result, so the size is recorded as zero.
			content, _ := call.ToolInput["content"].(string)
			a["content"] = content
		}
		r := e.Check(label, action, a)
		reason = r.Reason
		if r.Hint != "" {
			reason += ": " + r.Hint
		}
		if r.Decision == core.Allow {
			decision = "allow"
		}
	}
	out := map[string]any{"hookSpecificOutput": map[string]any{
		"hookEventName": "PreToolUse", "permissionDecision": decision, "permissionDecisionReason": reason,
	}}
	b, _ := json.Marshal(out)
	fmt.Println(string(b))
	return nil
}
