// Package keys stores P-256 private keys as JWK files readable by the owner only.
package keys

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"encoding/base64"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"

	"github.com/LHANTAEK/errandry/internal/jose"
)

type file struct {
	Kty string `json:"kty"`
	Crv string `json:"crv"`
	X   string `json:"x"`
	Y   string `json:"y"`
	D   string `json:"d"`
}

// Create makes a new key at path. It fails if the file exists.
func Create(path string) (*jose.SoftKey, error) {
	k, err := jose.NewSoftKey()
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}
	j := jose.ToJWK(k.Public())
	d := base64.RawURLEncoding.EncodeToString(k.Priv.D.FillBytes(make([]byte, 32)))
	b, _ := json.Marshal(file{Kty: j.Kty, Crv: j.Crv, X: j.X, Y: j.Y, D: d})
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	if _, err := f.Write(append(b, '\n')); err != nil {
		return nil, err
	}
	return k, f.Sync()
}

// Load reads a key file. It refuses a file that others can read.
func Load(path string) (*jose.SoftKey, error) {
	st, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if st.Mode().Perm()&0o077 != 0 {
		return nil, errors.New("key file " + path + " is readable by others; run: chmod 600 " + path)
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var f file
	if err := json.Unmarshal(b, &f); err != nil {
		return nil, err
	}
	d, err := base64.RawURLEncoding.DecodeString(f.D)
	if err != nil || len(d) != 32 {
		return nil, errors.New("bad private key in " + path)
	}
	k, err := ecdsa.ParseRawPrivateKey(elliptic.P256(), d)
	if err != nil {
		return nil, err
	}
	return &jose.SoftKey{Priv: k}, nil
}
