// Package jose implements the small part of JOSE that Errandry needs:
// canonical JSON (RFC 8785, restricted), ES256 compact JWS and JWK thumbprints.
// It uses only the Go standard library.
package jose

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Limits from core section 3.2.
const (
	MaxPayloadBytes = 65536
	MaxStringBytes  = 32768
	MaxDepth        = 8
	maxSafeInt      = 1<<53 - 1
)

var (
	keyPattern = regexp.MustCompile(`^[a-z0-9_]{1,64}$`)
	intPattern = regexp.MustCompile(`^-?(0|[1-9][0-9]*)$`)
)

// ErrNotCanonical is returned when a payload is valid JSON but is not the
// canonical serialization of itself, or breaks a limit of core 3.2.
var ErrNotCanonical = errors.New("payload is not canonical")

// Canonical serializes v. v may contain map[string]any, []any, string,
// int64, int, bool and nil. Any other type is an error.
func Canonical(v any) ([]byte, error) {
	var b bytes.Buffer
	if err := writeValue(&b, v, 1); err != nil {
		return nil, err
	}
	if b.Len() > MaxPayloadBytes {
		return nil, fmt.Errorf("%w: payload too large", ErrNotCanonical)
	}
	return b.Bytes(), nil
}

func writeValue(b *bytes.Buffer, v any, depth int) error {
	switch t := v.(type) {
	case nil:
		b.WriteString("null")
	case bool:
		if t {
			b.WriteString("true")
		} else {
			b.WriteString("false")
		}
	case int:
		return writeInt(b, int64(t))
	case int64:
		return writeInt(b, t)
	case string:
		return writeString(b, t)
	case []any:
		if depth > MaxDepth {
			return fmt.Errorf("%w: too deep", ErrNotCanonical)
		}
		b.WriteByte('[')
		for i, e := range t {
			if i > 0 {
				b.WriteByte(',')
			}
			if err := writeValue(b, e, depth+1); err != nil {
				return err
			}
		}
		b.WriteByte(']')
	case []string:
		arr := make([]any, len(t))
		for i, s := range t {
			arr[i] = s
		}
		return writeValue(b, arr, depth)
	case map[string]any:
		if depth > MaxDepth {
			return fmt.Errorf("%w: too deep", ErrNotCanonical)
		}
		keys := make([]string, 0, len(t))
		for k := range t {
			if !keyPattern.MatchString(k) {
				return fmt.Errorf("%w: bad key %q", ErrNotCanonical, k)
			}
			keys = append(keys, k)
		}
		// Keys are ASCII, so byte order equals the UTF-16 order RFC 8785 asks for.
		sort.Strings(keys)
		b.WriteByte('{')
		for i, k := range keys {
			if i > 0 {
				b.WriteByte(',')
			}
			b.WriteByte('"')
			b.WriteString(k)
			b.WriteString(`":`)
			if err := writeValue(b, t[k], depth+1); err != nil {
				return err
			}
		}
		b.WriteByte('}')
	default:
		return fmt.Errorf("%w: unsupported type %T", ErrNotCanonical, v)
	}
	return nil
}

func writeInt(b *bytes.Buffer, n int64) error {
	if n > maxSafeInt || n < -maxSafeInt {
		return fmt.Errorf("%w: integer out of range", ErrNotCanonical)
	}
	b.WriteString(strconv.FormatInt(n, 10))
	return nil
}

const hexDigits = "0123456789abcdef"

// writeString escapes exactly as ECMAScript JSON.stringify does, which is
// what RFC 8785 requires.
func writeString(b *bytes.Buffer, s string) error {
	if len(s) > MaxStringBytes {
		return fmt.Errorf("%w: string too long", ErrNotCanonical)
	}
	if !utf8.ValidString(s) {
		return fmt.Errorf("%w: invalid UTF-8", ErrNotCanonical)
	}
	b.WriteByte('"')
	for _, r := range s {
		switch r {
		case '"':
			b.WriteString(`\"`)
		case '\\':
			b.WriteString(`\\`)
		case '\b':
			b.WriteString(`\b`)
		case '\f':
			b.WriteString(`\f`)
		case '\n':
			b.WriteString(`\n`)
		case '\r':
			b.WriteString(`\r`)
		case '\t':
			b.WriteString(`\t`)
		default:
			if r < 0x20 {
				b.WriteString(`\u00`)
				b.WriteByte(hexDigits[r>>4])
				b.WriteByte(hexDigits[r&0xf])
			} else {
				b.WriteRune(r)
			}
		}
	}
	b.WriteByte('"')
	return nil
}

// ParseCanonical parses a payload and rejects it unless it is byte-for-byte
// the canonical form of the value it encodes. Integers come back as int64.
func ParseCanonical(data []byte) (map[string]any, error) {
	if len(data) > MaxPayloadBytes {
		return nil, fmt.Errorf("%w: payload too large", ErrNotCanonical)
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	var raw any
	if err := dec.Decode(&raw); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrNotCanonical, err)
	}
	if dec.More() {
		return nil, fmt.Errorf("%w: trailing data", ErrNotCanonical)
	}
	v, err := normalize(raw)
	if err != nil {
		return nil, err
	}
	obj, ok := v.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("%w: top level is not an object", ErrNotCanonical)
	}
	again, err := Canonical(obj)
	if err != nil {
		return nil, err
	}
	if !bytes.Equal(again, data) {
		return nil, ErrNotCanonical
	}
	return obj, nil
}

func normalize(v any) (any, error) {
	switch t := v.(type) {
	case nil, bool, string:
		return t, nil
	case json.Number:
		s := t.String()
		if !intPattern.MatchString(s) || strings.HasPrefix(s, "-0") {
			return nil, fmt.Errorf("%w: number %q is not a plain integer", ErrNotCanonical, s)
		}
		n, err := strconv.ParseInt(s, 10, 64)
		if err != nil || n > maxSafeInt || n < -maxSafeInt {
			return nil, fmt.Errorf("%w: integer out of range", ErrNotCanonical)
		}
		return n, nil
	case []any:
		out := make([]any, len(t))
		for i, e := range t {
			n, err := normalize(e)
			if err != nil {
				return nil, err
			}
			out[i] = n
		}
		return out, nil
	case map[string]any:
		out := make(map[string]any, len(t))
		for k, e := range t {
			n, err := normalize(e)
			if err != nil {
				return nil, err
			}
			out[k] = n
		}
		return out, nil
	}
	return nil, fmt.Errorf("%w: unexpected JSON value", ErrNotCanonical)
}
