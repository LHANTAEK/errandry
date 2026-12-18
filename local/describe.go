package local

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/LHANTAEK/errandry/core"
)

// Preset builds the permissions for one of the owner tool's presets
// (local binding 6.1). kind is read, write or calendar.
func Preset(kind, target string, overwrites, deletes int64, includeHidden bool) (GrantSpec, error) {
	var spec GrantSpec
	switch kind {
	case "read", "write":
		dir, err := absDir(target)
		if err != nil {
			return spec, err
		}
		actions := []any{"fs.list", "fs.read"}
		if kind == "write" {
			actions = append(actions, "fs.write")
		}
		p := map[string]any{"id": "files", "resource": "fs:" + strings.TrimSuffix(dir, "/") + "/*", "actions": actions}
		if !includeHidden {
			p["constraints"] = map[string]any{"hidden": map[string]any{"op": "eq", "value": "no"}}
		}
		spec.Permissions = append(spec.Permissions, p)
		// Replacing and deleting are always in a write grant. With a count
		// they have standing authority up to that count. Without one, each
		// operation needs the owner's approval (core 5.3).
		extra := func(id, action string, n int64) {
			q := map[string]any{"id": id, "resource": p["resource"], "actions": []any{action}}
			if !includeHidden {
				q["constraints"] = p["constraints"]
			}
			spec.Permissions = append(spec.Permissions, q)
			if n > 0 {
				aid := id + "_" + randHex(4)
				spec.Allowances = append(spec.Allowances, map[string]any{"id": aid, "unit": "count", "limit": n})
				q["allowances"] = []any{aid}
			}
		}
		if kind == "write" {
			extra("overwrite", "fs.overwrite", overwrites)
			extra("delete", "fs.delete", deletes)
		}
	case "calendar":
		test := map[string]any{"op": "eq", "value": int64(0)}
		switch target {
		case "today", "":
		case "week":
			test = map[string]any{"op": "between", "value": []any{int64(0), int64(6)}}
		default:
			return spec, fmt.Errorf("calendar range must be today or week")
		}
		spec.Permissions = append(spec.Permissions, map[string]any{
			"id": "calendar", "resource": "calendar:*", "actions": []any{"calendar.read"},
			"constraints": map[string]any{"days_from_today": test},
		})
	default:
		return spec, fmt.Errorf("unknown preset %q: use read, write or calendar", kind)
	}
	return spec, nil
}

func absDir(target string) (string, error) {
	if strings.HasPrefix(target, "~/") {
		home, _ := os.UserHomeDir()
		target = filepath.Join(home, target[2:])
	}
	abs, err := filepath.Abs(target)
	if err != nil {
		return "", err
	}
	// The grant names the real directory, so a link cannot move it later.
	real, err := filepath.EvalSymlinks(abs)
	if err != nil {
		return "", fmt.Errorf("%s: %w", target, err)
	}
	st, err := os.Stat(real)
	if err != nil || !st.IsDir() {
		return "", fmt.Errorf("%s is not a directory", target)
	}
	return real, nil
}

func tilde(p string) string {
	home, _ := os.UserHomeDir()
	if home != "" && strings.HasPrefix(p, home) {
		return "~" + strings.TrimPrefix(p, home)
	}
	return p
}

var verbs = map[string]string{
	"fs.list": "list", "fs.read": "read", "fs.write": "create new files",
	"fs.overwrite": "replace existing files", "fs.delete": "delete files",
	"calendar.read": "read events",
}

// Describe renders a grant as plain sentences, generated only from the
// verified object (core 4.5).
func Describe(g *core.Grant, counters map[string]core.Counter) []string {
	limits := map[string]core.Allowance{}
	for _, a := range g.Allowances {
		limits[a.ID] = a
	}
	var out []string
	for _, p := range g.Permissions {
		var acts []string
		for _, a := range p.Actions {
			if v, ok := verbs[a]; ok {
				acts = append(acts, v)
			} else {
				acts = append(acts, a)
			}
		}
		where := p.Resource
		switch {
		case strings.HasPrefix(where, "fs:"):
			where = "in " + tilde(strings.TrimSuffix(strings.TrimPrefix(where, "fs:"), "/*"))
		case where == "calendar:*":
			where = "in every calendar"
		case strings.HasPrefix(where, "calendar:"):
			where = "in calendar " + strings.TrimPrefix(where, "calendar:")
		}
		line := strings.Join(acts, ", ") + " " + where
		names := make([]string, 0, len(p.Constraints))
		for n := range p.Constraints {
			names = append(names, n)
		}
		sort.Strings(names)
		for _, n := range names {
			line += "; " + describeTest(n, p.Constraints[n])
		}
		for _, id := range p.Allowances {
			a := limits[id]
			used := counters[id].Consumed
			line += fmt.Sprintf("; at most %d %s (%d used)", a.Limit, unitWord(a.Unit, a.Limit), used)
		}
		if len(p.Allowances) == 0 && len(p.Actions) == 1 && (p.Actions[0] == "fs.overwrite" || p.Actions[0] == "fs.delete") {
			line += "; each time only with your approval"
		}
		out = append(out, line)
	}
	return out
}

func unitWord(unit string, n int64) string {
	if unit == "count" {
		if n == 1 {
			return "time"
		}
		return "times"
	}
	return unit
}

func describeTest(name string, t core.Test) string {
	switch {
	case name == "hidden" && t.Op == "eq" && t.Value == "no":
		return "no dotfiles"
	case name == "days_from_today" && t.Op == "eq" && t.Value == int64(0):
		return "today only"
	case name == "days_from_today" && t.Op == "between":
		if l, ok := t.Value.([]any); ok && len(l) == 2 {
			return fmt.Sprintf("from %v to %v days from today", l[0], l[1])
		}
	case t.Op == "in":
		if l, ok := t.Value.([]any); ok {
			parts := make([]string, len(l))
			for i, v := range l {
				parts[i] = fmt.Sprint(v)
			}
			return name + " one of " + strings.Join(parts, ", ")
		}
	case t.Op == "max":
		return fmt.Sprintf("%s at most %v", name, t.Value)
	case t.Op == "min":
		return fmt.Sprintf("%s at least %v", name, t.Value)
	case t.Op == "prefix":
		return fmt.Sprintf("%s under %v", name, t.Value)
	}
	return fmt.Sprintf("%s %s %v", name, t.Op, t.Value)
}

// TimeLeft renders the time until a grant expires.
func TimeLeft(g *core.Grant, now time.Time) string {
	d := time.Unix(g.Exp, 0).Sub(now).Round(time.Minute)
	if d < time.Minute {
		return "under a minute"
	}
	h, m := int(d.Hours()), int(d.Minutes())%60
	if h == 0 {
		return fmt.Sprintf("%dm", m)
	}
	return fmt.Sprintf("%dh %dm", h, m)
}

// shellQuote quotes a value for a suggested command. A value with a control
// character is replaced by a placeholder (local binding 4.1).
func shellQuote(s string) string {
	for _, r := range s {
		if r < 0x20 || r == 0x7f {
			return "<path>"
		}
	}
	if s != "" && strings.IndexFunc(s, func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || strings.ContainsRune("/._-~", r))
	}) < 0 {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// suggest builds the one-line command that would allow a refused operation.
// It is generated here from the operation; nothing in it comes from the agent
// except the quoted path.
func suggest(label, action string, args map[string]any) string {
	switch action {
	case "calendar.read":
		return "The owner can allow it with: errandry allow " + label + " calendar today"
	case "fs.list", "fs.read":
		p, _ := args["path"].(string)
		if action == "fs.read" {
			p = filepath.Dir(p)
		}
		return "The owner can allow it with: errandry allow " + label + " read " + shellQuote(tilde(p)) + " --for 2h"
	case "fs.write":
		p, _ := args["path"].(string)
		return "The owner can allow it with: errandry allow " + label + " write " + shellQuote(tilde(filepath.Dir(p))) + " --for 2h"
	case "fs.overwrite", "fs.delete":
		p, _ := args["path"].(string)
		return "The owner can allow it with: errandry allow " + label + " write " + shellQuote(tilde(filepath.Dir(p))) + " --for 2h"
	}
	return ""
}

func hintFor(reason, label, action string, args map[string]any) string {
	switch reason {
	case core.RNoPermission:
		return suggest(label, action, args)
	case core.RConstraintFailed:
		if h, _ := args["path"].(string); strings.Contains(h, "/.") {
			return "This grant does not cover dotfiles. The owner can add --hidden when granting."
		}
		return "The operation is outside the limits of the grant."
	case core.RAllowanceExceeded:
		return "The grant's limit for this kind of operation is used up."
	case core.RExpired, core.RRevoked, core.RReplaced:
		return "The grant is no longer valid. " + suggest(label, action, args)
	}
	return ""
}
