package mesh

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"os"
	"strings"
)

var invalid = errors.New("invalid Lyra identity or message")

const state = "identity.json"

var b64 = base64.StdEncoding
var raw = base64.RawURLEncoding

func random(n int) []byte { b := make([]byte, n); rand.Read(b); return b }

func hash(b []byte) []byte { v := sha256.Sum256(b); return v[:] }

func gcm(key []byte) cipher.AEAD {
	// Callers supply only SHA-256 digests or P-256 shared secrets.
	b, _ := aes.NewCipher(key)
	a, _ := cipher.NewGCMWithRandomNonce(b)
	return a
}

type Identity struct {
	User, DID, UUID, Peer string
	Key, CA, Leaf         []byte
	signer                *ecdsa.PrivateKey
	roots                 *x509.CertPool
}

func short(did string) string {
	b, e := raw.DecodeString(did)
	if e != nil || len(b) != 6 {
		return ""
	}
	return fmt.Sprintf("%X", b[:4])
}

func subject(user, did, kind string) string {
	return "lyra." + raw.EncodeToString(hash([]byte(did+user))) + "." + did + "." + kind
}

func certificate(data []byte) (*x509.Certificate, error) {
	if p, _ := pem.Decode(data); p != nil {
		data = p.Bytes
	}
	return x509.ParseCertificate(data)
}

func (i *Identity) verify(data []byte, kind string) (*ecdsa.PublicKey, string, error) {
	c, e := certificate(data)
	if e != nil || c.IsCA {
		return nil, "", invalid
	}
	_, e = c.Verify(x509.VerifyOptions{Roots: i.roots, KeyUsages: []x509.ExtKeyUsage{x509.ExtKeyUsageAny}})
	p := strings.Split(c.Subject.CommonName, ".")
	key, ok := c.PublicKey.(*ecdsa.PublicKey)
	if e != nil {
		return nil, "", reason("chain")
	}
	if !ok || key.Curve != elliptic.P256() || len(p) < 4 || short(p[2]) == "" || strings.Join(p[:4], ".") != subject(i.User, p[2], kind) {
		return nil, "", reason("subject")
	}
	return key, p[2], nil
}

func (i *Identity) validate() error {
	ca, e := certificate(i.CA)
	if e != nil || !ca.IsCA || i.User == "" || i.UUID == "" || i.Peer != "" && short(i.Peer) == "" {
		return reason("ca")
	}
	i.roots = x509.NewCertPool()
	i.roots.AddCert(ca)
	key, did, e := i.verify(i.Leaf, "14")
	if e != nil {
		return e
	}
	if did != i.DID {
		return invalid
	}
	i.signer, e = x509.ParseECPrivateKey(i.Key)
	if e != nil || !i.signer.PublicKey.Equal(key) {
		return reason("key_mismatch")
	}
	return nil
}

func privateFile(name string, data []byte) error {
	f, e := os.CreateTemp(".", ".xiaomi-*")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	_, e = f.Write(data)
	if err := f.Close(); err != nil || e != nil {
		return invalid
	}
	return os.Rename(f.Name(), name)
}

func (i *Identity) save() error {
	b, e := json.Marshal(i)
	if e != nil {
		return e
	}
	return privateFile(state, b)
}

func Restore() (*Identity, error) {
	b, e := os.ReadFile(state)
	if e != nil {
		return nil, e
	}
	i := new(Identity)
	if json.Unmarshal(b, i) != nil || i.validate() != nil {
		return nil, invalid
	}
	return i, nil
}
