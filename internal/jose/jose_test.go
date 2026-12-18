package jose

import (
	"errors"
	"strings"
	"testing"
)

func TestCanonicalSortsKeysAndEscapes(t *testing.T) {
	got, err := Canonical(map[string]any{"b": int64(2), "a": "x\"\n\u0001é", "c": []any{true, nil}})
	if err != nil {
		t.Fatal(err)
	}
	want := `{"a":"x\"\n\u0001é","b":2,"c":[true,null]}`
	if string(got) != want {
		t.Fatalf("got %s want %s", got, want)
	}
}

func TestParseCanonicalRejectsNonCanonical(t *testing.T) {
	bad := []string{
		`{"b":1,"a":2}`,          // key order
		`{"a": 1}`,               // whitespace
		`{"a":1,"a":2}`,          // duplicate key
		`{"a":1.0}`,              // fraction
		`{"a":1e3}`,              // exponent
		`{"a":-0}`,               // negative zero
		`{"a":"\` + `u0041"}`,    // needless escape
		`{"A":1}`,                // key pattern
		`{"a":9007199254740992}`, // out of range
		`[1]`,                    // not an object
		`{"a":1}x`,               // trailing data
	}
	for _, s := range bad {
		if _, err := ParseCanonical([]byte(s)); !errors.Is(err, ErrNotCanonical) {
			t.Errorf("%s: want ErrNotCanonical, got %v", s, err)
		}
	}
	if _, err := ParseCanonical([]byte(`{"a":1,"b":"é"}`)); err != nil {
		t.Errorf("canonical input rejected: %v", err)
	}
}

func TestSignVerifyRoundTrip(t *testing.T) {
	k, err := NewSoftKey()
	if err != nil {
		t.Fatal(err)
	}
	jws, err := Sign(k, "errandry-grant+jws", map[string]any{"ver": "0.1", "iat": int64(1)})
	if err != nil {
		t.Fatal(err)
	}
	p, err := Parse(jws, "errandry-grant+jws")
	if err != nil {
		t.Fatal(err)
	}
	if err := p.Verify(k.Public()); err != nil {
		t.Fatalf("verify: %v", err)
	}
	if _, err := Parse(jws, "errandry-invocation+jws"); !errors.Is(err, ErrMalformed) {
		t.Errorf("wrong typ accepted: %v", err)
	}
	other, _ := NewSoftKey()
	if err := p.Verify(other.Public()); !errors.Is(err, ErrBadSignature) {
		t.Errorf("wrong key accepted: %v", err)
	}
	// Flip one payload character.
	parts := strings.Split(jws, ".")
	forged, _ := Sign(k, "errandry-grant+jws", map[string]any{"ver": "0.1", "iat": int64(2)})
	fp := strings.Split(forged, ".")
	tampered := parts[0] + "." + fp[1] + "." + parts[2]
	tp, err := Parse(tampered, "errandry-grant+jws")
	if err != nil {
		t.Fatal(err)
	}
	if err := tp.Verify(k.Public()); !errors.Is(err, ErrBadSignature) {
		t.Errorf("tampered payload accepted: %v", err)
	}
}

func TestThumbprintIsStable(t *testing.T) {
	k, _ := NewSoftKey()
	a := Thumbprint(k.Public())
	pub, err := FromJWK(ToJWK(k.Public()))
	if err != nil {
		t.Fatal(err)
	}
	if b := Thumbprint(pub); a != b || len(a) != 43 {
		t.Fatalf("thumbprints differ or wrong length: %s %s", a, b)
	}
}
