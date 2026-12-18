package jose

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"math/big"
	"strings"
)

var b64 = base64.RawURLEncoding

// Errors returned by Verify. Callers map them to reason codes.
var (
	ErrMalformed    = errors.New("malformed JWS")
	ErrBadSignature = errors.New("bad signature")
)

// PublicJWK is a P-256 public key in JWK form.
type PublicJWK struct {
	Kty string `json:"kty"`
	Crv string `json:"crv"`
	X   string `json:"x"`
	Y   string `json:"y"`
}

// Signer produces ES256 signatures over a signing input. A software key and
// a hardware key both satisfy it.
type Signer interface {
	Public() *ecdsa.PublicKey
	// Sign returns the 64-byte r||s signature over SHA-256(input).
	Sign(input []byte) ([]byte, error)
}

// SoftKey is an in-memory P-256 key.
type SoftKey struct{ Priv *ecdsa.PrivateKey }

// NewSoftKey generates a P-256 key.
func NewSoftKey() (*SoftKey, error) {
	k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, err
	}
	return &SoftKey{Priv: k}, nil
}

func (k *SoftKey) Public() *ecdsa.PublicKey { return &k.Priv.PublicKey }

func (k *SoftKey) Sign(input []byte) ([]byte, error) {
	h := sha256.Sum256(input)
	r, s, err := ecdsa.Sign(rand.Reader, k.Priv, h[:])
	if err != nil {
		return nil, err
	}
	out := make([]byte, 64)
	r.FillBytes(out[:32])
	s.FillBytes(out[32:])
	return out, nil
}

// ToJWK converts a public key.
func ToJWK(pub *ecdsa.PublicKey) PublicJWK {
	x := make([]byte, 32)
	y := make([]byte, 32)
	pub.X.FillBytes(x)
	pub.Y.FillBytes(y)
	return PublicJWK{Kty: "EC", Crv: "P-256", X: b64.EncodeToString(x), Y: b64.EncodeToString(y)}
}

// FromJWK parses and validates a P-256 public JWK.
func FromJWK(j PublicJWK) (*ecdsa.PublicKey, error) {
	if j.Kty != "EC" || j.Crv != "P-256" {
		return nil, fmt.Errorf("unsupported key type %s/%s", j.Kty, j.Crv)
	}
	x, err := b64.DecodeString(j.X)
	if err != nil || len(x) != 32 {
		return nil, errors.New("bad x coordinate")
	}
	y, err := b64.DecodeString(j.Y)
	if err != nil || len(y) != 32 {
		return nil, errors.New("bad y coordinate")
	}
	pub := &ecdsa.PublicKey{Curve: elliptic.P256(), X: new(big.Int).SetBytes(x), Y: new(big.Int).SetBytes(y)}
	if !pub.Curve.IsOnCurve(pub.X, pub.Y) {
		return nil, errors.New("point is not on P-256")
	}
	return pub, nil
}

// Thumbprint is the RFC 7638 SHA-256 thumbprint, base64url without padding.
func Thumbprint(pub *ecdsa.PublicKey) string {
	j := ToJWK(pub)
	// RFC 7638: required members in lexicographic order, no whitespace.
	s := `{"crv":"` + j.Crv + `","kty":"` + j.Kty + `","x":"` + j.X + `","y":"` + j.Y + `"}`
	h := sha256.Sum256([]byte(s))
	return b64.EncodeToString(h[:])
}

// Hash is core 3.4: base64url SHA-256 of the bytes.
func Hash(data []byte) string {
	h := sha256.Sum256(data)
	return b64.EncodeToString(h[:])
}

// HashObject hashes the canonical form of an object.
func HashObject(v any) (string, error) {
	c, err := Canonical(v)
	if err != nil {
		return "", err
	}
	return Hash(c), nil
}

// Sign builds a compact JWS with header {alg, kid, typ} over the canonical
// payload.
func Sign(k Signer, typ string, payload map[string]any) (string, error) {
	body, err := Canonical(payload)
	if err != nil {
		return "", err
	}
	header, err := Canonical(map[string]any{"alg": "ES256", "kid": Thumbprint(k.Public()), "typ": typ})
	if err != nil {
		return "", err
	}
	input := b64.EncodeToString(header) + "." + b64.EncodeToString(body)
	sig, err := k.Sign([]byte(input))
	if err != nil {
		return "", err
	}
	return input + "." + b64.EncodeToString(sig), nil
}

// Parsed is a JWS whose structure has been checked. Its signature has not.
type Parsed struct {
	Kid     string
	Typ     string
	Payload map[string]any
	input   []byte
	sig     []byte
}

// Parse checks the structure of a compact JWS (core 3.1, 3.2) and that its
// typ is the expected one. It does not verify the signature.
func Parse(compact, wantTyp string) (*Parsed, error) {
	if len(compact) > 3*MaxPayloadBytes {
		return nil, fmt.Errorf("%w: too large", ErrMalformed)
	}
	parts := strings.Split(compact, ".")
	if len(parts) != 3 {
		return nil, fmt.Errorf("%w: want three parts", ErrMalformed)
	}
	hb, err := b64.Strict().DecodeString(parts[0])
	if err != nil {
		return nil, fmt.Errorf("%w: header encoding", ErrMalformed)
	}
	pb, err := b64.Strict().DecodeString(parts[1])
	if err != nil {
		return nil, fmt.Errorf("%w: payload encoding", ErrMalformed)
	}
	sig, err := b64.Strict().DecodeString(parts[2])
	if err != nil || len(sig) != 64 {
		return nil, fmt.Errorf("%w: signature encoding", ErrMalformed)
	}
	// r and s must each be in [1, n-1] (core 3.1).
	n := elliptic.P256().Params().N
	for _, half := range [][]byte{sig[:32], sig[32:]} {
		if v := new(big.Int).SetBytes(half); v.Sign() == 0 || v.Cmp(n) >= 0 {
			return nil, fmt.Errorf("%w: signature scalar out of range", ErrMalformed)
		}
	}
	header, err := ParseCanonical(hb)
	if err != nil {
		return nil, fmt.Errorf("%w: header: %v", ErrMalformed, err)
	}
	if len(header) != 3 {
		return nil, fmt.Errorf("%w: header must have exactly alg, kid, typ", ErrMalformed)
	}
	alg, _ := header["alg"].(string)
	kid, _ := header["kid"].(string)
	typ, _ := header["typ"].(string)
	if alg != "ES256" {
		return nil, fmt.Errorf("%w: alg must be ES256", ErrMalformed)
	}
	if typ != wantTyp {
		return nil, fmt.Errorf("%w: typ is %q, want %q", ErrMalformed, typ, wantTyp)
	}
	if len(kid) != 43 {
		return nil, fmt.Errorf("%w: kid is not a thumbprint", ErrMalformed)
	}
	payload, err := ParseCanonical(pb)
	if err != nil {
		return nil, fmt.Errorf("%w: payload: %v", ErrMalformed, err)
	}
	return &Parsed{Kid: kid, Typ: typ, Payload: payload, input: []byte(parts[0] + "." + parts[1]), sig: sig}, nil
}

// Ref is the reference to this signed object: the hash of its signing input
// (header and payload). It does not depend on the signature bytes, so the two
// valid encodings of one ECDSA signature name the same object (core 3.4).
func (p *Parsed) Ref() string { return Hash(p.input) }

// Ref computes the reference of a compact JWS without checking anything else.
// It returns "" if the string does not have three parts.
func Ref(compact string) string {
	i := strings.LastIndex(compact, ".")
	if i < 0 || strings.Count(compact, ".") != 2 {
		return ""
	}
	return Hash([]byte(compact[:i]))
}

// Verify checks the signature with pub, and that pub is the key named by kid.
func (p *Parsed) Verify(pub *ecdsa.PublicKey) error {
	if pub == nil || Thumbprint(pub) != p.Kid {
		return ErrBadSignature
	}
	h := sha256.Sum256(p.input)
	r := new(big.Int).SetBytes(p.sig[:32])
	s := new(big.Int).SetBytes(p.sig[32:])
	if !ecdsa.Verify(pub, h[:], r, s) {
		return ErrBadSignature
	}
	return nil
}
