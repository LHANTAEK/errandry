// Package mcp is a minimal Model Context Protocol server over stdio. It
// exposes the local enforcer's profile actions as tools (local binding 4.1).
// It implements only what a tool server needs and has no dependencies.
package mcp

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"github.com/LHANTAEK/errandry/core"
	"github.com/LHANTAEK/errandry/local"
)

type request struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type tool struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	InputSchema map[string]any `json:"inputSchema"`
}

func schema(props ...string) map[string]any {
	p := map[string]any{}
	req := []string{}
	for _, name := range props {
		p[name] = map[string]any{"type": "string"}
		req = append(req, name)
	}
	return map[string]any{"type": "object", "properties": p, "required": req, "additionalProperties": false}
}

// Tool descriptions are fixed text. They never include data from grants or
// files, so nothing an attacker writes can end up in a description.
var tools = []tool{
	{"fs_list", "List one directory. Works only inside folders the owner has granted through Errandry.", schema("path")},
	{"fs_read", "Read one text file by absolute path. Works only inside granted folders.", schema("path")},
	{"fs_write", "Create a new file with the given content. Fails if the file exists. Needs a write grant.", schema("path", "content")},
	{"fs_overwrite", "Replace the content of an existing file. Needs an overwrite allowance or the owner's approval.", schema("path", "content")},
	{"fs_delete", "Delete one file. Needs a delete allowance or the owner's approval.", schema("path")},
	{"calendar_read", "Read the events of one calendar on one date (YYYY-MM-DD). Needs a calendar grant.", schema("calendar", "date")},
	{"errandry_status", "Show what the owner currently allows this agent to do, and until when.", schema()},
}

// Serve runs the server until the input ends.
func Serve(e *local.Enforcer, label string, in io.Reader, out io.Writer) error {
	sc := bufio.NewScanner(in)
	sc.Buffer(make([]byte, 0, 1<<16), 1<<22)
	w := bufio.NewWriter(out)
	reply := func(id json.RawMessage, result any, errObj any) {
		msg := map[string]any{"jsonrpc": "2.0", "id": id}
		if errObj != nil {
			msg["error"] = errObj
		} else {
			msg["result"] = result
		}
		b, _ := json.Marshal(msg)
		w.Write(append(b, '\n'))
		w.Flush()
	}
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		var req request
		if err := json.Unmarshal([]byte(line), &req); err != nil {
			reply(nil, nil, map[string]any{"code": -32700, "message": "parse error"})
			continue
		}
		if req.ID == nil { // notification
			continue
		}
		switch req.Method {
		case "initialize":
			var p struct {
				ProtocolVersion string `json:"protocolVersion"`
			}
			json.Unmarshal(req.Params, &p)
			if p.ProtocolVersion == "" {
				p.ProtocolVersion = "2025-06-18"
			}
			reply(req.ID, map[string]any{
				"protocolVersion": p.ProtocolVersion,
				"capabilities":    map[string]any{"tools": map[string]any{}},
				"serverInfo":      map[string]any{"name": "errandry", "version": core.Version},
			}, nil)
		case "ping":
			reply(req.ID, map[string]any{}, nil)
		case "tools/list":
			reply(req.ID, map[string]any{"tools": tools}, nil)
		case "tools/call":
			var p struct {
				Name      string         `json:"name"`
				Arguments map[string]any `json:"arguments"`
			}
			if err := json.Unmarshal(req.Params, &p); err != nil {
				reply(req.ID, nil, map[string]any{"code": -32602, "message": "bad params"})
				continue
			}
			text, isErr := call(e, label, p.Name, p.Arguments)
			reply(req.ID, map[string]any{
				"content": []any{map[string]any{"type": "text", "text": text}}, "isError": isErr,
			}, nil)
		default:
			reply(req.ID, nil, map[string]any{"code": -32601, "message": "method not found"})
		}
	}
	return sc.Err()
}

func call(e *local.Enforcer, label, name string, args map[string]any) (string, bool) {
	if name == "errandry_status" {
		return Status(e, label), false
	}
	known := false
	for _, t := range tools {
		if t.Name == name {
			known = true
		}
	}
	if !known {
		return "malformed: unknown tool", true
	}
	if args == nil {
		args = map[string]any{}
	}
	action := strings.Replace(name, "_", ".", 1)
	r := e.Call(label, action, args)
	if r.Decision == core.Allow && r.Status != core.StatusFailed {
		if r.Output == "" {
			return r.Hint, false
		}
		return r.Output, false
	}
	// A denial starts with the reason code, then one line the owner could act on.
	text := r.Reason
	if r.Decision == core.Allow {
		text = "failed"
	}
	if r.Output != "" {
		text += ": " + r.Output
	}
	if r.Hint != "" {
		text += "\n" + r.Hint
	}
	return text, true
}

// Status renders the live grants of one agent in generated text.
func Status(e *local.Enforcer, label string) string {
	live, err := e.Live(label)
	if err != nil {
		return "state_unavailable"
	}
	if len(live) == 0 {
		return "No active grants. The owner can create one with: errandry allow " + label + " read <folder>"
	}
	var b strings.Builder
	for _, lg := range live {
		fmt.Fprintf(&b, "grant %s (expires in %s)\n", lg.Grant.Jti[:10], local.TimeLeft(lg.Grant, e.Now()))
		for _, line := range local.Describe(lg.Grant, lg.Counters) {
			fmt.Fprintf(&b, "  - %s\n", line)
		}
	}
	return strings.TrimRight(b.String(), "\n")
}
