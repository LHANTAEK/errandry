package rail

import (
	"encoding/base64"
	"encoding/json"
	"strings"
)

func mustJSON(v any) []byte {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return b
}

func jsonUnmarshal(b []byte, v any) { json.Unmarshal(b, v) }

// decodeAll returns the decoded header and payload of a compact JWS.
func decodeAll(jws string) []string {
	var out []string
	parts := strings.Split(jws, ".")
	for i := 0; i < 2 && i < len(parts); i++ {
		if b, err := base64.RawURLEncoding.DecodeString(parts[i]); err == nil {
			out = append(out, string(b))
		}
	}
	return out
}

func containsAny(s string, subs ...string) bool {
	for _, x := range subs {
		if strings.Contains(s, x) {
			return true
		}
	}
	return false
}

// stringValues returns every string value found anywhere in a JSON document.
func stringValues(doc string) []string {
	var v any
	if json.Unmarshal([]byte(doc), &v) != nil {
		return nil
	}
	var out []string
	var walk func(any)
	walk = func(x any) {
		switch t := x.(type) {
		case string:
			out = append(out, t)
		case []any:
			for _, e := range t {
				walk(e)
			}
		case map[string]any:
			for _, e := range t {
				walk(e)
			}
		}
	}
	walk(v)
	return out
}
