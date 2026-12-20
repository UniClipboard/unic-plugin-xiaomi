package mesh

import (
	"bytes"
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
	"time"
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
	User, DID, UUID, Peer, PeerAdvert string
	Key, CA, Leaf                     []byte
	signer                            *ecdsa.PrivateKey
	issuer                            *x509.Certificate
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
	// The cloud can return a compact PEM envelope. Only whitespace
	// between the certificate delimiters is insignificant.
	const begin = "-----BEGIN CERTIFICATE-----"
	const end = "-----END CERTIFICATE-----"
	if len(data) > 0 && data[0] == 0x30 {
		return x509.ParseCertificate(data)
	}
	text := bytes.TrimSpace(data)
	if len(text) < len(begin)+len(end) || !bytes.HasPrefix(text, []byte(begin)) || !bytes.HasSuffix(text, []byte(end)) {
		return nil, invalid
	}
	body := bytes.Join(bytes.Fields(text[len(begin):len(text)-len(end)]), nil)
	der, e := b64.DecodeString(string(body))
	if e != nil {
		return nil, invalid
	}
	return x509.ParseCertificate(der)
}

func (i *Identity) verify(data []byte, kind string) (*ecdsa.PublicKey, string, error) {
	c, e := certificate(data)
	if e != nil || c.IsCA {
		return nil, "", invalid
	}
	if err := i.verifyIssuer(c); err != nil {
		return nil, "", err
	}
	p := strings.Split(c.Subject.CommonName, ".")
	key, ok := c.PublicKey.(*ecdsa.PublicKey)
	if !ok || key.Curve != elliptic.P256() {
		return nil, "", reason("peer_curve")
	}
	if len(p) < 4 || p[0] != "lyra" || p[3] == "" {
		return nil, "", reason("subject")
	}
	if p[2] == "" || len(p[2]) > 256 || kind != "" && short(p[2]) == "" {
		return nil, "", reason("subject_device")
	}
	// The phone type comes from the matched advert. The certificate
	// platform suffix varies by firmware and is outside the account digest.
	if kind == "" {
		kind = p[3]
	}
	if strings.Join(p[:4], ".") != subject(i.User, p[2], kind) {
		return nil, "", reason("subject")
	}
	return key, p[2], nil
}

// The issuer comes only from the authenticated lv2Cert endpoint or
// its private local snapshot. A peer can supply only the leaf.
func (i *Identity) verifyIssuer(leaf *x509.Certificate) error {
	issuer := i.issuer
	if issuer.Version != 3 || issuer.BasicConstraintsValid {
		roots := x509.NewCertPool()
		roots.AddCert(issuer)
		chains, err := leaf.Verify(x509.VerifyOptions{Roots: roots, KeyUsages: []x509.ExtKeyUsage{x509.ExtKeyUsageAny}})
		if err != nil || len(chains) != 1 || len(chains[0]) != 2 {
			return reason("chain")
		}
		return nil
	}
	// A Lyra Cert2 without BasicConstraints is a protocol signing key.
	// Never install it as a CA or fall back here after a failed PKIX check.
	if issuer.KeyUsage != 0 && issuer.KeyUsage&x509.KeyUsageCertSign == 0 {
		return reason("issuer_usage")
	}
	if len(issuer.UnhandledCriticalExtensions) != 0 || len(leaf.UnhandledCriticalExtensions) != 0 || issuer.PermittedDNSDomainsCritical {
		return reason("critical_extension")
	}
	if leaf.KeyUsage != 0 && leaf.KeyUsage&x509.KeyUsageDigitalSignature == 0 {
		return reason("leaf_usage")
	}
	now := time.Now()
	if now.Before(issuer.NotBefore) || now.After(issuer.NotAfter) || now.Before(leaf.NotBefore) || now.After(leaf.NotAfter) {
		return reason("validity")
	}
	if !bytes.Equal(leaf.RawIssuer, issuer.RawSubject) || bytes.Equal(leaf.RawSubjectPublicKeyInfo, issuer.RawSubjectPublicKeyInfo) {
		return reason("issuer_binding")
	}
	switch leaf.SignatureAlgorithm {
	case x509.ECDSAWithSHA256, x509.ECDSAWithSHA384, x509.ECDSAWithSHA512, x509.SHA256WithRSA, x509.SHA384WithRSA, x509.SHA512WithRSA, x509.SHA256WithRSAPSS, x509.SHA384WithRSAPSS, x509.SHA512WithRSAPSS, x509.PureEd25519:
	default:
		return reason("signature_algorithm")
	}
	if issuer.CheckSignature(leaf.SignatureAlgorithm, leaf.RawTBSCertificate, leaf.Signature) != nil {
		return reason("issuer_signature")
	}
	return nil
}

func (i *Identity) validate() error {
	ca, e := certificate(i.CA)
	if e == invalid {
		return reason("ca_encoding")
	}
	if e != nil {
		return reason("ca_x509")
	}
	if ca.BasicConstraintsValid && !ca.IsCA || ca.Version == 2 {
		return reason("ca_constraints")
	}
	if i.User == "" || i.UUID == "" || (i.Peer == "") != (i.PeerAdvert == "") || i.Peer != "" && len(i.PeerAdvert) != 8 {
		return reason("metadata")
	}
	i.issuer = ca
	// Mesh peers expect conventional line-wrapped PEM.
	leaf, err := certificate(i.Leaf)
	if err != nil {
		return reason("leaf_parse")
	}
	i.Leaf = pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: leaf.Raw})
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

func (i *Identity) Save(status *Status) error {
	status.Set("identity_save")
	if i.save() != nil {
		status.Fail(reason("write"))
		return reason("write")
	}
	return nil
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
