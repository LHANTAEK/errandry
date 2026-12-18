package local

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"syscall"
	"time"

	"github.com/LHANTAEK/errandry/core"
)

// Actions and Special are the catalog of the local profiles (files, calendar).
var Actions = map[string]string{
	"fs.list": "fs:", "fs.read": "fs:", "fs.write": "fs:", "fs.overwrite": "fs:", "fs.delete": "fs:",
	"calendar.read": "calendar:",
}

// Special holds the profile-specific patterns of core 4.2.
var Special = map[string]string{"calendar:*": "calendar:"}

var fsEffects = map[string][]string{
	"fs.list": {"read"}, "fs.read": {"read"}, "fs.write": {"write"},
	"fs.overwrite": {"irreversible"}, "fs.delete": {"irreversible"},
}

const (
	maxRead    = 1 << 20
	maxContent = 32768
)

// prepared is an operation that has been resolved and is ready to execute
// through the handle that was checked.
type prepared struct {
	op   *core.Operation
	exec func() (string, error)
	done func()
}

// errUncertain marks a failure after which the effect may have happened.
// The operation is then recorded as unknown and keeps its charges.
type errUncertain struct{ err error }

func (e errUncertain) Error() string { return e.err.Error() }

// checkOpen verifies, on the open descriptor itself, that the file is the
// kind of object the profile allows: a regular file with exactly one hard
// link. Checking the descriptor closes the gap between looking at a path
// and opening it.
func checkOpen(f *os.File) error {
	st, err := f.Stat()
	if err != nil {
		return err
	}
	sys, ok := st.Sys().(*syscall.Stat_t)
	if !st.Mode().IsRegular() || !ok || sys.Nlink != 1 {
		return errors.New("not a regular file with one link")
	}
	return nil
}

func closedArgs(args map[string]any, names ...string) bool {
	if len(args) != len(names) {
		return false
	}
	for _, n := range names {
		if _, ok := args[n].(string); !ok {
			return false
		}
	}
	return true
}

// grantedRoot finds the longest directory the grant allows for this action
// that is a component-wise prefix of path.
func grantedRoot(g *core.Grant, action, path string) string {
	best := ""
	for _, p := range g.Permissions {
		if !strings.HasPrefix(p.Resource, "fs:") || !strings.HasSuffix(p.Resource, "/*") {
			continue
		}
		has := false
		for _, a := range p.Actions {
			if a == action {
				has = true
			}
		}
		root := strings.TrimSuffix(strings.TrimPrefix(p.Resource, "fs:"), "/*")
		if root == "" {
			root = "/"
		}
		covers := path == root || strings.HasPrefix(path, strings.TrimSuffix(root, "/")+"/")
		if has && covers && len(root) > len(best) {
			best = root
		}
	}
	return best
}

// prepareFS implements the files profile's path resolution (profiles/files.md).
func prepareFS(in *core.Invocation, g *core.Grant) (*prepared, string) {
	action := in.Action
	withContent := action == "fs.write" || action == "fs.overwrite"
	if (withContent && !closedArgs(in.Args, "path", "content")) || (!withContent && !closedArgs(in.Args, "path")) {
		return nil, core.RMalformed
	}
	path := in.Args["path"].(string)
	content, _ := in.Args["content"].(string)
	if !filepath.IsAbs(path) || filepath.Clean(path) != path || strings.ContainsRune(path, 0) ||
		len(path) > 4096 || len(content) > maxContent {
		return nil, core.RMalformed
	}
	rootDir := grantedRoot(g, action, path)
	if rootDir == "" {
		return nil, core.RNoPermission
	}
	rel := strings.TrimPrefix(strings.TrimPrefix(path, strings.TrimSuffix(rootDir, "/")), "/")
	if rel == "" {
		rel = "."
	}
	if st, err := os.Lstat(rootDir); err != nil || !st.IsDir() {
		return nil, core.RNoPermission
	}
	root, err := os.OpenRoot(rootDir)
	if err != nil {
		return nil, core.RNoPermission
	}
	fail := func() (*prepared, string) { root.Close(); return nil, core.RNoPermission }

	// Walk every component. No symbolic links anywhere.
	hidden := "no"
	exists := true
	if rel != "." {
		parts := strings.Split(rel, "/")
		for i, part := range parts {
			if strings.HasPrefix(part, ".") {
				hidden = "yes"
			}
			st, err := root.Lstat(strings.Join(parts[:i+1], "/"))
			last := i == len(parts)-1
			switch {
			case err != nil && last && errors.Is(err, os.ErrNotExist):
				exists = false
			case err != nil:
				return fail()
			case st.Mode()&os.ModeSymlink != 0:
				return fail()
			case !last && !st.IsDir():
				return fail()
			case last:
				if action == "fs.list" && !st.IsDir() {
					return fail()
				}
				if action == "fs.read" || action == "fs.overwrite" || action == "fs.delete" {
					sys, ok := st.Sys().(*syscall.Stat_t)
					if !st.Mode().IsRegular() || !ok || sys.Nlink != 1 {
						return fail()
					}
				}
			}
		}
	}
	ext := ""
	if base := filepath.Base(path); strings.LastIndex(base, ".") > 0 {
		ext = strings.ToLower(base[strings.LastIndex(base, ".")+1:])
	}
	size := int64(0)
	charges := map[string]int64{"count": 1}
	if withContent {
		size = int64(len(content))
		charges["bytes"] = size
	}
	op := &core.Operation{
		Resource: "fs:" + path,
		Facts:    map[string]any{"path": path, "ext": ext, "size": size, "hidden": hidden},
		Effects:  fsEffects[action],
		Charges:  charges,
	}
	exec := func() (string, error) {
		if !exists && action != "fs.write" {
			return "", fmt.Errorf("not found: %s", path)
		}
		switch action {
		case "fs.list":
			d, err := root.Open(rel)
			if err != nil {
				return "", err
			}
			defer d.Close()
			entries, err := d.ReadDir(-1)
			if err != nil {
				return "", err
			}
			var lines []string
			dotfiles := 0
			for _, e := range entries {
				name := e.Name()
				if strings.HasPrefix(name, ".") {
					dotfiles++ // names of dotfiles are not listed
					continue
				}
				if e.IsDir() {
					name += "/"
				} else if info, err := e.Info(); err == nil {
					name = fmt.Sprintf("%s\t%d bytes", name, info.Size())
				}
				lines = append(lines, name)
			}
			sort.Strings(lines)
			if dotfiles > 0 {
				lines = append(lines, fmt.Sprintf("(%d dotfile(s) not shown)", dotfiles))
			}
			return strings.Join(lines, "\n"), nil
		case "fs.read":
			f, err := root.OpenFile(rel, os.O_RDONLY|syscall.O_NOFOLLOW, 0)
			if err != nil {
				return "", err
			}
			defer f.Close()
			if err := checkOpen(f); err != nil {
				return "", err
			}
			b, err := io.ReadAll(io.LimitReader(f, maxRead+1))
			if err != nil {
				return "", err
			}
			if len(b) > maxRead {
				return "", errors.New("file is larger than 1 MiB")
			}
			return string(b), nil
		case "fs.write", "fs.overwrite":
			// fs.write creates exclusively. fs.overwrite opens without
			// truncating, checks the descriptor, and only then truncates
			// through that same descriptor.
			flags := os.O_WRONLY | syscall.O_NOFOLLOW
			if action == "fs.write" {
				flags |= os.O_CREATE | os.O_EXCL
			}
			f, err := root.OpenFile(rel, flags, 0o644)
			if err != nil {
				return "", err
			}
			if err := checkOpen(f); err != nil {
				f.Close()
				if action == "fs.write" {
					return "", errUncertain{err} // the file was created
				}
				return "", err
			}
			// From here on the file may have been changed.
			if action == "fs.overwrite" {
				if err := f.Truncate(0); err != nil {
					f.Close()
					return "", errUncertain{err}
				}
			}
			if _, err := f.WriteString(content); err != nil {
				f.Close()
				return "", errUncertain{err}
			}
			if err := f.Close(); err != nil {
				return "", errUncertain{err}
			}
			return fmt.Sprintf("wrote %d bytes to %s", size, path), nil
		case "fs.delete":
			// Check the descriptor, then remove by name. The check and the
			// removal are not one atomic step (threat model, known gaps).
			f, err := root.OpenFile(rel, os.O_RDONLY|syscall.O_NOFOLLOW, 0)
			if err != nil {
				return "", err
			}
			err = checkOpen(f)
			f.Close()
			if err != nil {
				return "", err
			}
			if err := root.Remove(rel); err != nil {
				if errors.Is(err, os.ErrNotExist) || errors.Is(err, os.ErrPermission) {
					return "", err
				}
				return "", errUncertain{err}
			}
			return "deleted " + path, nil
		}
		return "", errors.New("unknown action")
	}
	return &prepared{op: op, exec: exec, done: func() { root.Close() }}, ""
}

var (
	reCalName = regexp.MustCompile(`^[A-Za-z0-9 _-]{1,64}$`)
	reDate    = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)
)

// prepareCalendar implements the calendar profile. Events come from
// <calendarDir>/<name>.ics.
func prepareCalendar(in *core.Invocation, calendarDir string, now time.Time) (*prepared, string) {
	if !closedArgs(in.Args, "calendar", "date") {
		return nil, core.RMalformed
	}
	name := in.Args["calendar"].(string)
	date := in.Args["date"].(string)
	if !reCalName.MatchString(name) || !reDate.MatchString(date) {
		return nil, core.RMalformed
	}
	day, err := time.ParseInLocation("2006-01-02", date, time.UTC)
	if err != nil {
		return nil, core.RMalformed
	}
	// Civil-day difference: both dates as UTC midnights, so daylight saving
	// changes cannot shift the count.
	y, m, d := now.Date()
	today := time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
	days := int64(day.Sub(today) / (24 * time.Hour))
	op := &core.Operation{
		Resource: "calendar:" + name,
		Facts:    map[string]any{"calendar": name, "date": date, "days_from_today": days},
		Effects:  []string{"read"},
		Charges:  map[string]int64{"count": 1},
	}
	exec := func() (string, error) {
		if calendarDir == "" {
			return "", errors.New("no calendar source is configured; run: errandry calendar-source <dir>")
		}
		f, err := os.Open(filepath.Join(calendarDir, name+".ics"))
		if err != nil {
			return "", fmt.Errorf("calendar %q not found", name)
		}
		defer f.Close()
		events := eventsOn(f, strings.ReplaceAll(date, "-", ""))
		if len(events) == 0 {
			return "no events on " + date, nil
		}
		return strings.Join(events, "\n"), nil
	}
	return &prepared{op: op, exec: exec, done: func() {}}, ""
}

// eventsOn is a small iCalendar reader: it returns one line per VEVENT whose
// DTSTART falls on the given YYYYMMDD day.
func eventsOn(r io.Reader, day string) []string {
	var out []string
	var cur map[string]string
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 64*1024), 1<<20)
	var lines []string
	for sc.Scan() {
		line := strings.TrimRight(sc.Text(), "\r")
		if (strings.HasPrefix(line, " ") || strings.HasPrefix(line, "\t")) && len(lines) > 0 {
			lines[len(lines)-1] += line[1:] // unfold
			continue
		}
		lines = append(lines, line)
	}
	for _, line := range lines {
		switch {
		case line == "BEGIN:VEVENT":
			cur = map[string]string{}
		case line == "END:VEVENT" && cur != nil:
			if strings.HasPrefix(cur["DTSTART"], day) {
				t := "all day"
				if s := cur["DTSTART"]; len(s) >= 13 && s[8] == 'T' {
					t = s[9:11] + ":" + s[11:13]
					if e := cur["DTEND"]; len(e) >= 13 && e[8] == 'T' {
						t += "-" + e[9:11] + ":" + e[11:13]
					}
				}
				line := t + "  " + cur["SUMMARY"]
				if loc := cur["LOCATION"]; loc != "" {
					line += "  (" + loc + ")"
				}
				out = append(out, line)
			}
			cur = nil
		case cur != nil:
			if i := strings.Index(line, ":"); i > 0 {
				key := line[:i]
				if j := strings.Index(key, ";"); j > 0 {
					key = key[:j]
				}
				cur[key] = line[i+1:]
			}
		}
	}
	sort.Strings(out)
	return out
}
