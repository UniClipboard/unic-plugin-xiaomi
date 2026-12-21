package process

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/asn1"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"io"
	"math/big"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/UniClipboard/unic-plugin-xiaomi/internal/mesh"
	kcp "github.com/xtaci/kcp-go/v5"
)

type msg = mesh.Message

var enc = base64.StdEncoding
var secret = bytes.Repeat([]byte{7}, 32)

func digest(b []byte) []byte { h := sha256.Sum256(b); return h[:] }

func box(b []byte) cipher.AEAD {
	a, _ := aes.NewCipher(b)
	g, _ := cipher.NewGCMWithRandomNonce(a)
	return g
}

func must[T any](v T, e error) T {
	if e != nil {
		panic("fixture error")
	}
	return v
}

func check(v bool) {
	if !v {
		panic("invalid exchange")
	}
}

func mark(name string) {
	check(os.WriteFile(filepath.Join(os.Getenv("SIM_DIR"), name), nil, 0600) == nil)
}

type simulator struct {
	ca         *x509.Certificate
	key        *ecdsa.PrivateKey
	challenges int
	count      int
	restored   bool
}

// Go emits v3 certificates. Encode a synthetic v1 issuer without extensions.
func legacyIssuer(ca *x509.Certificate, key *ecdsa.PrivateKey) *x509.Certificate {
	alg := pkix.AlgorithmIdentifier{Algorithm: asn1.ObjectIdentifier{1, 2, 840, 10045, 4, 3, 2}}
	name := ca.Subject.ToRDNSequence()
	tbs := must(asn1.Marshal(struct {
		Serial    *big.Int
		Algorithm pkix.AlgorithmIdentifier
		Issuer    pkix.RDNSequence
		Validity  struct{ Start, End time.Time }
		Subject   pkix.RDNSequence
		Public    asn1.RawValue
	}{ca.SerialNumber, alg, name, struct{ Start, End time.Time }{ca.NotBefore, ca.NotAfter}, name, asn1.RawValue{FullBytes: ca.RawSubjectPublicKeyInfo}}))
	sig := must(ecdsa.SignASN1(rand.Reader, key, digest(tbs)))
	der := must(asn1.Marshal(struct {
		Body      asn1.RawValue
		Algorithm pkix.AlgorithmIdentifier
		Signature asn1.BitString
	}{asn1.RawValue{FullBytes: tbs}, alg, asn1.BitString{Bytes: sig, BitLength: 8 * len(sig)}}))
	return must(x509.ParseCertificate(der))
}

func newSimulator() *simulator {
	dir := os.Getenv("SIM_DIR")
	check(dir != "")
	file := filepath.Join(dir, "fixture.key")
	data, e := os.ReadFile(file)
	s := &simulator{restored: e == nil}
	if e == nil {
		s.key = must(x509.ParseECPrivateKey(data))
		// Give every challenge its own markers across process restarts.
		for marked("poll-" + strconv.Itoa(s.challenges+1)) {
			s.challenges++
		}
	} else {
		s.key = must(ecdsa.GenerateKey(elliptic.P256(), rand.Reader))
		check(os.WriteFile(file, must(x509.MarshalECPrivateKey(s.key)), 0600) == nil)
	}
	ca := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "Fixture CA"}, NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour), BasicConstraintsValid: true, IsCA: true, KeyUsage: x509.KeyUsageCertSign}
	switch os.Getenv("SIM_FAILURE") {
	case "direct", "direct_wrong", "direct_expired", "direct_foreign":
		ca.BasicConstraintsValid = false
		ca.IsCA = false
		ca.KeyUsage = 0
	case "non_ca":
		ca.IsCA = false
	}
	s.ca = must(x509.ParseCertificate(must(x509.CreateCertificate(rand.Reader, ca, ca, &s.key.PublicKey, s.key))))
	switch os.Getenv("SIM_FAILURE") {
	case "legacy", "wrong_key":
		s.ca = legacyIssuer(s.ca, s.key)
	}
	return s
}

func (s *simulator) issue(subject pkix.Name, pub any) []byte {
	leaf := &x509.Certificate{SerialNumber: big.NewInt(2), Subject: subject, NotBefore: s.ca.NotBefore, NotAfter: s.ca.NotAfter, KeyUsage: x509.KeyUsageDigitalSignature}
	switch os.Getenv("SIM_FAILURE") {
	case "direct_wrong":
		other := must(ecdsa.GenerateKey(elliptic.P256(), rand.Reader))
		issuer := *s.ca
		issuer.PublicKey = &other.PublicKey
		return must(x509.CreateCertificate(rand.Reader, leaf, &issuer, pub, other))
	case "direct_expired":
		leaf.NotAfter = time.Now().Add(-time.Minute)
	case "direct_foreign":
		leaf.Subject.CommonName = "lyra.foreign.AQIDBAUG.14"
	}
	return must(x509.CreateCertificate(rand.Reader, leaf, s.ca, pub, s.key))
}

func cert(b []byte) []byte { return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: b}) }

func (s *simulator) RoundTrip(r *http.Request) (*http.Response, error) {
	check(!s.restored || marked("resume-login"))
	failure := os.Getenv("SIM_FAILURE")
	var data string
	h := http.Header{}
	switch r.URL.Path {
	case "/pass/serviceLogin":
		if r.Header.Get("Cookie") == "" {
			data = `{"callback":"https://sts-idm.api.io.mi.com/sts","qs":"fixture"}`
		} else {
			mark("exchange-" + strconv.Itoa(s.challenges))
			data = `{"location":"https://sts-idm.api.io.mi.com/sts","nonce":123,"ssecurity":"` + enc.EncodeToString(secret) + `"}`
		}
	case "/longPolling/loginUrl":
		s.challenges++
		id := strconv.Itoa(s.challenges)
		data = `{"code":0,"loginUrl":"https://account.xiaomi.com/synthetic/` + id + `","lp":"https://c3.lp.account.xiaomi.com/poll?session=` + id + `"}`
	case "/poll":
		_, err := os.Stat("login.png")
		check(os.IsNotExist(err))
		id := strconv.Itoa(s.challenges)
		check(r.URL.Query().Get("session") == id && !marked("poll-"+id))
		mark("poll-" + id)
		return poll(r, id, failure)
	case "/sts":
		if failure == "token" {
			break
		}
		h.Add("Set-Cookie", "serviceToken=synthetic")
	default:
		if failure == "http" {
			return &http.Response{StatusCode: 403, Header: h, Body: io.NopCloser(strings.NewReader("never-emit-this"))}, nil
		}
		check(r.Method == "POST" && r.ParseForm() == nil)
		key := digest(append(secret, must(enc.DecodeString(r.Form.Get("_nonce")))...))
		g := box(key)
		body := must(g.Open(nil, nil, must(enc.DecodeString(r.Form.Get("data"))), nil))
		der := s.ca.Raw
		if strings.HasSuffix(r.URL.Path, "/getCert") {
			var v struct{ CSR string }
			check(json.Unmarshal(body, &v) == nil)
			block, _ := pem.Decode([]byte(v.CSR))
			csr := must(x509.ParseCertificateRequest(block.Bytes))
			check(csr.CheckSignature() == nil)
			if failure == "cert" || marked("bad-cert-"+strconv.Itoa(s.challenges)) {
				csr.Subject.CommonName = "never-emit-this"
			}
			if marked("delay-cert-" + strconv.Itoa(s.challenges)) {
				mark("pending")
				<-r.Context().Done()
				// Deliver a valid old certificate only after a new run starts.
				lateCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
				defer cancel()
				check(waitMarker(lateCtx, "release-cert-"+strconv.Itoa(s.challenges+1)))
				mark("late")
			}
			if failure == "save" {
				check(os.Mkdir("identity.json", 0700) == nil)
			}
			der = s.issue(csr.Subject, csr.PublicKey)
		}
		payload := strings.ReplaceAll(string(cert(der)), "\n", "")
		if strings.HasSuffix(r.URL.Path, "/lv2Cert") {
			switch failure {
			case "wrong_key":
				other := must(ecdsa.GenerateKey(elliptic.P256(), rand.Reader))
				payload = string(cert(legacyIssuer(&x509.Certificate{Subject: s.ca.Subject, SerialNumber: s.ca.SerialNumber, NotBefore: s.ca.NotBefore, NotAfter: s.ca.NotAfter, RawSubjectPublicKeyInfo: must(x509.MarshalPKIXPublicKey(&other.PublicKey))}, other).Raw))
			case "bad_ca":
				payload = "-----BEGIN CERTIFICATE-----invalid!-----END CERTIFICATE-----"
			case "not_ca":
				payload = string(cert(s.issue(pkix.Name{CommonName: "test"}, &s.key.PublicKey)))
			}
		}
		reply := must(json.Marshal(map[string]any{"code": 0, "result": map[string]string{"cert": payload}}))
		data = enc.EncodeToString(g.Seal(nil, nil, reply, nil))
	}
	return &http.Response{StatusCode: 200, Header: h, Body: io.NopCloser(strings.NewReader(data))}, nil
}

func (s *simulator) discover(ctx context.Context, i *mesh.Identity) (mesh.Phone, error) {
	check(i.User == "123")
	if os.Getenv("SIM_FAILURE") == "account" {
		b := append([]byte{2, 65, 1, 1, 2, 3, 4}, digest([]byte("456"))[:2]...)
		return i.Advert(enc.EncodeToString(append(b, 10, 3, 1, 1, 1)), net.IPv4(127, 0, 0, 1))
	}
	if s.restored {
		mark("rediscovered")
	}
	listener := must(net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)}))
	addr := listener.LocalAddr().(*net.UDPAddr)
	b := append([]byte{2, 65, 1, 1, 2, 3, 4}, digest([]byte("123"))[:2]...)
	b = binary.BigEndian.AppendUint16(append(b, 0, 2, 1, 2, 10, 3, 1), uint16(addr.Port))
	s.count++
	index := s.count
	go func() {
		defer listener.Close()
		defer func() {
			if recover() != nil && ctx.Err() == nil {
				mark("reject")
			}
		}()
		s.phone(ctx, listener, index)
	}()
	return i.Advert(enc.EncodeToString(b), addr.IP)
}

// A phone sends a single fragmented KCP message for each Lyra envelope.
// UDPSession.Write would turn each MSS-sized slice into a separate message.
func (s *simulator) phone(ctx context.Context, c *net.UDPConn, index int) {
	var peer *net.UDPAddr
	k := kcp.NewKCP(0x12345678, func(b []byte, n int) { must(c.WriteToUDP(b[:n], peer)) })
	k.NoDelay(1, 10, 2, 1)
	k.SetMtu(1400)
	tick := func() {
		k.Update()
		b := make([]byte, 4096)
		c.SetReadDeadline(time.Now().Add(15 * time.Millisecond))
		n, addr, e := c.ReadFromUDP(b)
		if e == nil {
			peer = addr
			check(k.Input(b[:n], kcp.IKCP_PACKET_REGULAR, true) == 0)
		}
	}
	send := func(kind byte, b msg) { check(k.Send(mesh.Frame(kind, b)) == 0); tick(); tick() }
	read := func(kind byte) msg {
		until := time.Now().Add(10 * time.Second)
		for k.PeekSize() < 0 {
			check(time.Now().Before(until))
			tick()
		}
		b := make(msg, 8192)
		n := k.Recv(b)
		check(n >= 4 && b[0] == kind && int(binary.BigEndian.Uint16(b[2:])) == n)
		return b[4:n]
	}
	check(read(9).Get(2).Get(2).Value(2) == 1)
	dev := msg{}.Text(2, "01020304").Text(4, strings.ToUpper(hex.EncodeToString(digest([]byte("123"))[:2])))
	send(9, msg{}.Data(2, msg{}.Data(2, msg{}.Num(2, 2).Data(4, msg{}.Data(2, dev)))))
	ann := func() msg { return read(17).Get(2).Get(1) }
	offer := ann()
	tx := offer.Value(3)
	check(offer.Get(5).Get(6).Value(2) == 16 && string(offer.Get(5).Get(6).Get(4)) == "00150323")
	respond := func(b msg, protected bool) {
		a := msg{}.Num(1, 7).Num(2, 1).Num(3, tx)
		if protected {
			a = a.Num(4, 1)
		}
		send(17, msg{}.Data(2, msg{}.Data(1, a.Data(5, b))))
	}
	respond(msg{}.Num(1, 5).Data(6, msg{}.Num(1, 10000)), false)
	pair := func(b msg) {
		respond(msg{}.Num(1, 6).Data(7, msg{}.Num(1, 4).Data(2, msg{}.Num(1, 2).Num(2, 4).Data(6, b))), false)
	}
	suite := ann().Get(5).Get(7).Get(2).Get(6).Get(2).Get(1)
	client := suite.Get(5).Get(2)
	priv := must(ecdh.P256().GenerateKey(rand.Reader))
	pub := priv.PublicKey().Bytes()
	shared := must(priv.ECDH(must(ecdh.P256().NewPublicKey(client))))
	g := box(shared)
	signer := must(ecdsa.GenerateKey(elliptic.P256(), rand.Reader))
	did := "fixture-device-identifier"
	cn := "lyra." + base64.RawURLEncoding.EncodeToString(digest([]byte(did+"123"))) + "." + did + ".01.1"
	if index == 1 && !s.restored {
		cn = "lyra." + base64.RawURLEncoding.EncodeToString(digest([]byte(did+"456"))) + "." + did + ".01.1"
	}
	leaf := s.issue(pkix.Name{CommonName: cn}, &signer.PublicKey)
	sig := must(ecdsa.SignASN1(rand.Reader, signer, digest(append(pub, client...))))
	cred := g.Seal(nil, nil, msg{}.Data(1, cert(leaf)).Data(2, sig), nil)
	nonce := make([]byte, 32)
	rand.Read(nonce)
	info := msg{}.Num(1, 1).Data(2, nonce).Num(3, 16).Num(4, 8).Data(5, msg{}.Num(1, 1).Data(2, pub))
	pair(msg{}.Num(1, 2).Data(3, msg{}.Data(1, info).Data(2, cred)))
	if index == 1 && !s.restored {
		for until := time.Now().Add(350 * time.Millisecond); time.Now().Before(until); {
			tick()
			check(k.PeekSize() < 0)
		}
		mark("rejected-foreign")
		return
	}
	reply := msg(must(g.Open(nil, nil, ann().Get(5).Get(7).Get(2).Get(6).Get(4).Get(1), nil)))
	block, _ := pem.Decode(reply.Get(1))
	leafCert := must(x509.ParseCertificate(block.Bytes))
	if os.Getenv("SIM_FAILURE") == "direct" {
		check(ecdsa.VerifyASN1(&s.key.PublicKey, digest(leafCert.RawTBSCertificate), leafCert.Signature))
	} else {
		check(leafCert.CheckSignatureFrom(s.ca) == nil)
	}
	check(ecdsa.VerifyASN1(leafCert.PublicKey.(*ecdsa.PublicKey), digest(bytes.Join([][]byte{client, pub}, nil)), reply.Get(2)))
	salt := must(hex.DecodeString("329bfc53393655d75ab08398ca9191effaa337f2e0beb573b1f9a3d015576480"))
	session := box(must(hkdf.Key(sha256.New, shared, salt, string(bytes.Join([][]byte{suite.Get(2), nonce}, nil)), 32)))
	pair(msg{}.Num(1, 4).Data(5, msg{}.Data(1, session.Seal(nil, nil, append(shared, pub...), nil))))
	open := func(b msg) msg { return must(session.Open(nil, nil, b, nil)) }
	check(string(open(ann().Get(5)).Get(2).Get(2)) == "00150323")
	respond(session.Seal(nil, nil, []byte{8, 2, 26, 2, 24, 1}, nil), true)
	check(open(ann().Get(5)).Value(1) == 3)
	check(open(read(41)[2:])[0] == 0)
	send(41, session.Seal([]byte{1, 1}, nil, msg{0}.Num(1, 1).Data(5, msg{}.Num(1, 1)), nil))
	replySync := open(read(41)[2:])
	check(replySync[0] == 0 && replySync[1:].Value(1) == 2 && replySync[1:].Get(6).Get(3).Get(15) != nil)
	if s.restored {
		mark("restored")
	} else if os.Getenv("SIM_FAILURE") == "relogin" && index <= 3 {
		// The live transport must use the same certificate as the saved identity.
		stored := must(mesh.Restore())
		check(bytes.Equal(stored.Leaf, cert(leafCert.Raw)))
		mark("link-" + strconv.Itoa(index))
		b := read(41)
		check(b[0] == 7 && b[1] == 1 && string(mesh.Plain(open(b[2:]))) == "synthetic link check")
		mark("sent-" + strconv.Itoa(index))
	} else if index > 2 {
		mark("reconnected")
	} else {
		mark("ready")
		b := read(41)
		check(b[0] == 7 && b[1] == 1)
		text := open(b[2:])
		check(string(mesh.Plain(text)) == strings.Repeat("界", 1024))
		push := func(m msg) { send(41, session.Seal([]byte{1, 1}, nil, m, nil)) }
		push(text)
		push(mesh.Clipboard(2, []byte{255}))
		push(mesh.Clipboard(3, make([]byte, 3073)))
		push(mesh.Clipboard(4, []byte("模拟回传")))
		push(mesh.Clipboard(4, []byte("模拟回传")))
		for until := time.Now().Add(400 * time.Millisecond); time.Now().Before(until); {
			tick()
		}
		mark("roundtrip")
		respond(msg{}.Num(1, 4).Data(5, nil), false)
		time.Sleep(300 * time.Millisecond)
		return
	}
	<-ctx.Done()
}
