package mesh

import (
	"bytes"
	"context"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"runtime"
	"strings"
	"time"
)

const serviceName = "00150323"

type Session struct {
	listener  *listener
	Offer     Message
	local     uint64
	published *publication
	*Link
	phone                Phone
	Image                *ImageOffer
	tx, peer             uint64
	box                  cipher.AEAD
	deadline, last, ping time.Time
	seq                  byte
	seen                 map[[12]byte]struct{}
}

func (i *Identity) hello(reply bool) Message {
	now := uint64(time.Now().UnixMilli())
	dev := Message{}.Text(2, short(i.DID)).Num(3, 1).Text(4, fmt.Sprintf("%X", hash([]byte(i.User))[:2])).Num(5, 14).Text(6, "UniClipboard").Text(8, "0.1.0").Num(9, 262274).Data(10, []byte{13, 1, 16, 0, 0}).Text(11, runtime.GOOS).Data(12, []byte{8, 1}).Num(13, 256).Text(15, runtime.GOOS)
	body := Message{}.Num(1, now).Data(2, dev).Num(3, 256).Data(6, []byte{8, 128, 2, 42, 0}).Data(6, []byte{8, 128, 64, 42, 0}).Data(7, nil).Data(8, nil)
	if reply {
		return Frame(9, Message{}.Data(2, Message{}.Data(2, Message{}.Num(1, now&0xffffffff).Num(2, 2).Data(4, body))))
	}
	return Frame(9, Message{}.Data(2, Message{}.Data(2, Message{}.Num(1, now&0xffffffff).Num(2, 1).Data(3, body))))
}

func (i *Identity) syncFrame(reply bool) (Message, error) {
	nonce := random(32)
	sig, e := ecdsa.SignASN1(rand.Reader, i.signer, hash(nonce))
	if e != nil {
		return nil, invalid
	}
	leaf, e := certificate(i.Leaf)
	if e != nil {
		return nil, invalid
	}
	cred := Message{}.Data(1, nonce).Data(2, leaf.Raw).Data(3, sig)
	group := Message{}.Num(1, 1).Data(3, Message{}.Num(1, 3).Data(4, cred))
	did := short(i.DID)
	dev := Message{}.Text(1, "UniClipboard").Num(2, 14).Text(3, did+strings.Repeat("0", 56)).Text(4, fmt.Sprintf("%X", hash([]byte(i.User)))).Num(10, 1).Text(12, "6.0.456.10.fullCnRelease.0905162")
	for _, app := range []string{"com.milink.service", "pcmanager"} {
		dev = dev.Data(14, Message{}.Text(1, "universalClipboard").Text(2, app).Num(4, 1))
	}
	dev = dev.Data(15, group).Num(16, 1).Num(18, 16383).Text(19, "cn").Text(20, "PC").Text(23, did).Text(24, "PC").Num(26, 1).Num(27, 1).Num(28, 1).Num(29, 1).Text(32, i.UUID).Num(33, 1000).Text(34, runtime.GOOS).Text(37, "UniClipboard").Text(39, i.User).Num(40, 1)
	if reply {
		return Message{0}.Num(1, 2).Data(6, Message{}.Num(1, 1).Num(2, 1).Data(3, dev)), nil
	}
	return Message{0}.Num(1, 1).Data(5, Message{}.Num(1, 1).Data(2, dev)), nil
}

func (s *Session) read() (Message, error) {
	for {
		b, e := s.next(s.deadline)
		if e != nil || b == nil {
			return nil, invalid
		}
		if b[0] == 9 {
			inner := b[4:].Get(2).Get(2)
			if inner.Value(2) == 4 {
				if c := inner.Get(6); c.Value(2) == 1 && s.keepalive(c.Value(1)) != nil {
					return nil, invalid
				}
				continue
			}
			if s.peer == 0 && inner.Value(2) == 2 {
				return inner.Get(4).Get(2), nil
			}
		}
		if b[0] != 17 {
			continue
		}
		a := b[4:].Get(2).Get(1)
		if a.Value(3) != s.tx || a.Value(2) != max(s.local, 1) || a.Value(1) == 0 || a.Value(1) > 255 || s.peer != 0 && s.peer != a.Value(1) {
			continue
		}
		s.peer = a.Value(1)
		if s.box != nil {
			if a.Value(4) != 1 {
				return nil, invalid
			}
			return s.box.Open(nil, nil, a.Get(5), nil)
		}
		return a.Get(5), nil
	}
}

func (s *Session) announce(payload Message) error {
	b := Message{}.Num(1, max(s.local, 1))
	if s.peer != 0 {
		b = b.Num(2, s.peer)
	}
	b = b.Num(3, s.tx)
	if s.box != nil {
		b = b.Num(4, 1)
		payload = s.box.Seal(nil, nil, payload, nil)
	}
	return s.send(Frame(17, Message{}.Data(2, Message{}.Data(1, b.Data(5, payload)))))
}

func pairRecord(frame Message) Message {
	auth := Message{}.Num(1, 2).Num(2, 4).Data(6, frame)
	return Message{}.Num(1, 6).Data(7, Message{}.Num(1, 4).Data(2, auth))
}
func (s *Session) pair(frame Message) (Message, error) {
	if s.announce(pairRecord(frame)) != nil {
		return nil, invalid
	}
	reply, e := s.read()
	r := reply.Get(7).Get(2).Get(6)
	if e != nil || reply.Value(1) != 6 || r.Value(1) != frame.Value(1)+1 {
		return nil, invalid
	}
	return r, nil
}

func (s *Session) authenticate(i *Identity, p Phone) (string, error) {
	priv, e := ecdh.P256().GenerateKey(rand.Reader)
	if e != nil {
		return "", reason("ephemeral")
	}
	pub := priv.PublicKey().Bytes()
	nonce := random(32)
	suite := Message{}.Num(1, 1).Data(2, nonce).Num(3, 16).Num(4, 8).Data(5, Message{}.Num(1, 1).Data(2, pub))
	flag := Message{}.Num(1, 1)
	notify, e := s.pair(Message{}.Num(1, 1).Data(2, Message{}.Data(1, suite).Data(2, flag).Data(3, flag)))
	info := notify.Get(3).Get(1)
	point := info.Get(5).Get(2)
	if e != nil || info.Value(1) != 1 || info.Value(3)&16 == 0 || info.Value(4)&8 == 0 || info.Get(5).Value(1) != 1 || len(info.Get(2)) != 32 {
		return "", reason("notify")
	}
	server, e := ecdh.P256().NewPublicKey(point)
	if e != nil {
		return "", reason("server_point")
	}
	secret, e := priv.ECDH(server)
	if e != nil {
		return "", reason("shared_secret")
	}
	box := gcm(secret)
	plain, e := box.Open(nil, nil, notify.Get(3).Get(2), nil)
	if e != nil {
		return "", reason("peer_record")
	}
	cred := Message(plain)
	key, did, e := i.verify(cred.Get(1), "")
	if e != nil {
		return "", e
	}
	if id := short(did); id != "" && id != p.ID {
		return "", reason("peer_device")
	}
	if i.Peer != "" && (i.Peer != did || i.PeerAdvert != p.ID) || !ecdsa.VerifyASN1(key, hash(bytes.Join([][]byte{point, pub}, nil)), cred.Get(2)) {
		return "", reason("peer_proof")
	}
	sig, e := ecdsa.SignASN1(rand.Reader, i.signer, hash(append(pub, point...)))
	if e != nil {
		return "", reason("client_signature")
	}
	sealed := box.Seal(nil, nil, Message{}.Data(1, i.Leaf).Data(2, sig), nil)
	finished, e := s.pair(Message{}.Num(1, 3).Data(4, Message{}.Data(1, sealed)))
	if e != nil {
		return "", reason("server_finished")
	}
	s.box, e = recordKey(secret, nonce, info.Get(2))
	if e != nil {
		return "", e
	}
	proof, e := s.box.Open(nil, nil, finished.Get(5).Get(1), nil)
	if e != nil || subtle.ConstantTimeCompare(proof, append(secret, point...)) != 1 {
		return "", reason("finished_proof")
	}
	return did, nil
}

func Connect(ctx context.Context, i *Identity, p Phone) (*Session, error) {
	l, e := Dial(ctx, p)
	if e != nil {
		return nil, e
	}
	s := &Session{phone: p, Link: l, tx: uint64(binary.BigEndian.Uint32(random(4))&0x7fffffff) | 1, deadline: time.Now().Add(10 * time.Second), seen: make(map[[12]byte]struct{})}
	if e = s.open(i, p, serviceName, nil); e != nil {
		l.Close()
		return nil, e
	}
	return s, nil
}

func (s *Session) open(i *Identity, p Phone, name string, private []byte) error {
	if s.send(i.hello(false)) != nil {
		return reason("hello_send")
	}
	dev, e := s.read()
	uid := hash([]byte(i.User))
	if e != nil {
		return reason("hello_read")
	}
	if string(dev.Get(2)) != p.ID {
		return reason("hello_device")
	}
	if !strings.EqualFold(string(dev.Get(4)), fmt.Sprintf("%X", uid[:2])) {
		return reason("hello_account")
	}
	r := random(8)
	feature := Message{}.Data(1, r).Data(2, hash(append(r, uid...)))
	offer := Message{}.Num(1, 15000).Num(2, 16).Num(3, 35).Text(4, name).Data(5, feature)
	if s.announce(Message{}.Num(1, 5).Data(6, offer)) != nil {
		return reason("offer_send")
	}
	ack, e := s.read()
	// A category-5 response acknowledges the transaction. Only a
	// successful AccountPair proof can authorize the following session.
	if e != nil {
		return reason("offer_read")
	}
	if ack.Value(1) != 5 {
		return reason("offer_category")
	}
	did, e := s.authenticate(i, p)
	if e != nil {
		return e
	}
	req := Message{}.Num(1, 1).Text(2, name)
	if private != nil {
		req = req.Data(3, private).Num(4, 1)
	}
	req = req.Num(5, 10000).Num(7, 1)
	if s.announce(Message{}.Num(1, 1).Data(2, req)) != nil {
		return reason("service_request")
	}
	resp, e := s.read()
	if e != nil || resp.Value(1) != 2 || resp.Get(3) == nil || resp.Get(3).Value(1) != 0 {
		return reason("service_response")
	}
	if s.announce(Message{}.Num(1, 3).Data(4, nil)) != nil {
		return reason("service_confirm")
	}
	if private != nil {
		return nil
	}
	if i.Peer == "" {
		i.Peer, i.PeerAdvert = did, p.ID
		if i.save() != nil {
			i.Peer, i.PeerAdvert = "", ""
			return reason("peer_save")
		}
	}
	sync, e := i.syncFrame(false)
	if e != nil {
		return invalid
	}
	s.last = time.Now()
	s.ping = s.last
	return s.write(sync)
}

func (s *Session) write(b []byte) error {
	if len(s.seen) >= 8192 {
		return invalid
	}
	record := s.box.Seal([]byte{byte(s.peer), 1}, nil, b, nil)
	// Both directions share a record key. Reject reflected ciphertext too.
	s.seen[[12]byte(record[2:14])] = struct{}{}
	return s.send(Frame(41, record))
}

func (s *Session) Send(b []byte) error {
	if !Valid(b) {
		return invalid
	}
	s.seq = (s.seq + 1) & 127
	return s.write(Clipboard(s.seq, b))
}

func (s *Session) Poll(i *Identity) ([]byte, error) {
	if s.published != nil && time.Now().After(s.published.until) {
		s.clearImage()
	}
	if time.Since(s.last) > 45*time.Second {
		return nil, invalid
	}
	if time.Since(s.ping) > 15*time.Second {
		s.ping = time.Now()
		if s.keepalive(0) != nil {
			return nil, invalid
		}
	}
	b, e := s.next(time.Now().Add(100 * time.Millisecond))
	if e != nil || b == nil {
		return nil, e
	}
	switch b[0] {
	case 9:
		c := b[4:].Get(2).Get(2)
		if c.Value(2) == 4 || c.Value(2) == 5 {
			s.last = time.Now()
			if q := c.Get(6); q.Value(2) == 1 {
				return nil, s.keepalive(q.Value(1))
			}
		}
	case 17:
		s.Offer = b[4:].Get(2).Get(1)
		if b[4:].Get(2).Get(1).Value(3) == s.tx {
			return nil, invalid
		}
	case 41:
		if len(b) < 34 || b[4] != 1 || b[5] != 1 {
			return nil, nil
		}
		nonce := [12]byte(b[6:18])
		if _, ok := s.seen[nonce]; ok {
			return nil, nil
		}
		plain, e := s.box.Open(nil, nil, b[6:], nil)
		if e != nil || len(s.seen) >= 8192 {
			return nil, invalid
		}
		s.seen[nonce] = struct{}{}
		s.last = time.Now()
		if len(plain) > 1 && plain[0] == 0 && Message(plain[1:]).Value(1) == 1 {
			reply, err := i.syncFrame(true)
			if err != nil {
				return nil, err
			}
			return nil, s.write(reply)
		}
		b, offer := parseClip(plain)
		if b != nil || offer != nil {
			s.clearImage()
		}
		s.Image = offer
		return b, nil
	}
	return nil, nil
}

func (s *Session) Publish(i *Identity, data []byte, kind string) error {
	s.clearImage()
	if kind == "text/plain" {
		return s.Send(data)
	}
	s.seq = (s.seq + 1) & 127
	code, name := byte(157), "Clipboard.png"
	if kind == "image/jpeg" {
		code, name = 155, "Clipboard.jpg"
	}
	if s.listen(i) != nil {
		return reason("image_listener")
	}
	s.published = &publication{data, kind, name, s.seq, time.Now().Add(2 * time.Minute)}
	t := append(Message{0, 2, 32 | s.seq&15, s.seq << 1, code, byte(len(name))}, name...)
	return s.write(Message{1}.Num(1, 4).Data(8, Message{}.Data(1, t)))
}

func recordKey(secret, client, server []byte) (cipher.AEAD, error) {
	salt, _ := hex.DecodeString("329bfc53393655d75ab08398ca9191effaa337f2e0beb573b1f9a3d015576480")
	key, e := hkdf.Key(sha256.New, secret, salt, string(append(client[:len(client):len(client)], server...)), 32)
	if e != nil {
		return nil, invalid
	}
	return gcm(key), nil
}
