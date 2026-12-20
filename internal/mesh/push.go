package mesh

import (
	"context"
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/rand"
	"net"
	"time"
)

// Like mi-connect-lite's WaitingStatus, decline an unavailable cached
// session with status 203. Keep the original transaction and deadline.
// Only a fresh AccountPair can authorize a clipboard stream.
func (s *Session) clientNotify() (Message, error) {
	for attempt := 0; attempt < 2; attempt++ {
		a, e := s.read()
		if e != nil {
			if attempt > 0 {
				return nil, reason("pair_retry_timeout")
			}
			return nil, reason("pair_timeout")
		}
		if a.Value(1) != 6 {
			return nil, reason("pair_category")
		}
		auth := a.Get(7).Get(2)
		if len(auth) == 0 {
			return nil, reason("pair_empty")
		}
		kind, method := auth.Value(1), auth.Value(2)
		if kind == 2 || kind == 6 {
			if method == 4 {
				return auth.Get(6), nil
			}
			if method == 1 {
				return nil, reason("pair_status")
			}
		}
		if kind == 5 && method == 6 {
			return nil, reason("pair_key_only")
		}
		if attempt > 0 {
			return nil, reason("pair_retry_rejected")
		}
		status := Message{}.Num(1, 203).Text(2, "device not logged in")
		reply := Message{}.Num(1, 6).Num(2, 1).Data(3, status)
		if s.announce(Message{}.Num(1, 6).Data(7, Message{}.Num(1, 4).Data(2, reply))) != nil {
			return nil, reason("pair_retry_send")
		}
	}
	return nil, invalid
}

func (s *Session) respond(i *Identity) error {
	r := random(8)
	feature := Message{}.Data(1, r).Data(2, hash(append(r, hash([]byte(i.User))...)))
	ack := Message{}.Num(1, 10000).Num(2, 16).Data(5, feature)
	if s.announce(Message{}.Num(1, 5).Data(6, ack)) != nil {
		return invalid
	}
	frame, e := s.clientNotify()
	if e != nil {
		return e
	}

	if frame.Value(1) != 1 {
		return reason("pair_frame")
	}
	info := frame.Get(2).Get(1)
	if info.Value(1) != 1 || info.Value(3)&16 == 0 || info.Value(4)&8 == 0 || info.Get(5).Value(1) != 1 || len(info.Get(2)) != 32 {
		return reason("client_notify")
	}
	point := info.Get(5).Get(2)
	client, e := ecdh.P256().NewPublicKey(point)
	if e != nil {
		return invalid
	}
	priv, e := ecdh.P256().GenerateKey(rand.Reader)
	if e != nil {
		return invalid
	}
	secret, e := priv.ECDH(client)
	if e != nil {
		return invalid
	}
	pub := priv.PublicKey().Bytes()
	sig, e := ecdsa.SignASN1(rand.Reader, i.signer, hash(append(pub, point...)))
	if e != nil {
		return invalid
	}
	box := gcm(secret)
	sealed := box.Seal(nil, nil, Message{}.Data(1, i.Leaf).Data(2, sig), nil)
	nonce := random(32)
	suite := Message{}.Num(1, 1).Data(2, nonce).Num(3, 16).Num(4, 8).Data(5, Message{}.Num(1, 1).Data(2, pub))
	flag := Message{}.Num(1, 1)
	finish, e := s.pair(Message{}.Num(1, 2).Data(3, Message{}.Data(1, suite).Data(2, sealed).Data(3, flag).Data(4, flag)))
	if e != nil {
		return reason("client_finished")
	}
	plain, e := box.Open(nil, nil, finish.Get(4).Get(1), nil)
	if e != nil {
		return reason("client_record")
	}
	cred := Message(plain)
	key, did, e := i.verify(cred.Get(1), "")
	if e != nil || i.Peer == "" || did != i.Peer || !ecdsa.VerifyASN1(key, hash(append(point[:len(point):len(point)], pub...)), cred.Get(2)) {
		return reason("client_identity")
	}
	session, e := recordKey(secret, info.Get(2), nonce)
	if e != nil {
		return invalid
	}
	proof := session.Seal(nil, nil, append(secret, pub...), nil)
	if s.announce(pairRecord(Message{}.Num(1, 4).Data(5, Message{}.Data(1, proof)))) != nil {
		return invalid
	}
	s.box = session
	return nil
}

type publication struct {
	data       []byte
	mime, name string
	seq        byte
	until      time.Time
}

func (c stream) serve(p *publication, channel uint32, allowed func() bool) error {
	b, e := c.raw(c.until)
	h := body(b, 0)
	if e != nil || number(h, 0) != channel || number(h, 2) < 1024 {
		return reason("channel_negotiation")
	}
	mtu := min(number(h, 2), uint32(32768))
	if c.send(group(4, integer(0, channel), integer(1, mtu))) != nil {
		return invalid
	}
	for requests := 0; requests < 4; requests++ {
		b, e = c.read()
		if e != nil {
			return reason("image_request")
		}
		msg := Message(value(body(b, 1), 5, 0))
		req := msg.Get(3)
		if msg.Value(1) == 4 {
			req = msg.Get(6)
		} else if msg.Value(1) != 1 {
			return reason("request_type")
		}
		if req == nil || req.Value(1) != uint64(p.seq) || req.Value(2) != 0 || !allowed() {
			return reason("request_denied")
		}
		if msg.Value(1) == 4 {
			return c.transmit(p, int(mtu)-256, allowed)
		}
		info := Message{}.Text(1, p.name).Num(2, uint64(len(p.data)))
		reply := Message{}.Num(1, 3).Data(5, Message{}.Num(1, uint64(p.seq)).Data(3, Message{}.Num(1, 0).Data(2, info)))
		if c.write(group(1, node(5, 0, reply))) != nil {
			return invalid
		}
	}
	return invalid
}

func (c stream) transmit(p *publication, chunk int, allowed func() bool) error {
	const id = 1
	meta := group(0, node(4, 0, order.AppendUint64(nil, uint64(len(p.data)))), node(5, 1, []byte(p.mime)), node(5, 2, []byte(p.name)), node(5, 3, nil))
	if c.write(group(2, integer(0, id), integer(1, 1), node(257, 2, meta[8:]))) != nil {
		return invalid
	}
	event := func(want uint32) bool {
		b, e := c.read()
		v := body(b, 2)
		return e == nil && number(v, 0) == id && number(v, 1) == want
	}
	if !event(2) {
		return reason("stream_rejected")
	}
	for pos := 0; ; {
		if !allowed() || time.Now().After(c.until) {
			return reason("image_revoked")
		}
		for c.k.WaitSnd() > 32 {
			if time.Now().After(c.until) || c.input(c.until) != nil {
				return reason("stream_stalled")
			}
		}
		end := min(pos+chunk, len(p.data))
		if c.write(group(3, integer(0, id), node(4, 1, order.AppendUint64(nil, uint64(pos))), integer(2, uint32(end-pos)), node(5, 3, p.data[pos:end]))) != nil {
			return reason("stream_write")
		}
		if pos == end {
			break
		}
		pos = end
	}
	if !event(3) {
		return reason("stream_unconfirmed")
	}
	return nil
}

func (s *Session) Serve(ctx context.Context, i *Identity, allowed func() bool, status *Status) error {
	a := s.Offer
	s.Offer = nil
	p := s.published
	if p == nil || a.Get(5).Value(1) != 5 || a.Value(1) == 0 || a.Value(1) > 255 || time.Now().After(p.until) || !allowed() {
		return nil
	}
	name := string(a.Get(5).Get(6).Get(4))
	if name != clipService && name != "pcmanager:universalClipboard" && name != "com.xiaomi.hyperConnect:universalClipboard" {
		status.Set("connected other_service")
		return nil
	}
	if s.local == 1 {
		status.Set("connected image_link_pair")
	} else {
		status.Set("connected image_pair")
	}
	c := &Session{Link: s.Link, tx: a.Value(3), peer: a.Value(1), local: s.local, deadline: minTime(p.until, time.Now().Add(6*time.Second))}
	if c.local == 0 {
		c.local = 2
	}
	if e := c.respond(i); e != nil {
		return e
	}
	b, e := c.read()
	req := b.Get(2)
	if e != nil || b.Value(1) != 1 || string(req.Get(2)) != name {
		return reason("image_service")
	}
	port := req.Get(3).Get(10)
	key := port.Get(4)
	if len(key) != 32 || port.Value(1) == 0 || !allowed() {
		return reason("image_port")
	}
	reply := Message{}.Num(3, 1).Data(4, Message{}.Num(1, 1))
	if c.announce(Message{}.Num(1, 2).Data(3, reply)) != nil {
		return invalid
	}
	if b, e = c.read(); e != nil || b.Value(1) != 3 {
		return reason("image_confirm")
	}
	sock, e := net.ListenUDP("udp4", &net.UDPAddr{IP: s.socket.LocalAddr().(*net.UDPAddr).IP})
	if e != nil {
		return invalid
	}
	l := link(ctx, sock, &net.UDPAddr{IP: s.phone.Addr.IP})
	defer l.Close()
	const channel = 1
	data := Message{}.Num(1, port.Value(1)).Num(2, channel).Num(3, uint64(sock.LocalAddr().(*net.UDPAddr).Port)).Num(5, 1).Data(7, random(32))
	header := make([]byte, 16)
	header[0], header[2], header[3] = 16, 3, 16
	order.PutUint16(header[4:], uint16(len(data)+16))
	if c.send(Frame(41, c.box.Seal([]byte{byte(c.peer), 1}, nil, append(header, data...), nil))) != nil {
		return invalid
	}
	if _, e = c.next(time.Now().Add(30 * time.Millisecond)); e != nil {
		return invalid
	}
	status.Set("connected image_port")
	ch := stream{l, gcm(key), minTime(p.until, time.Now().Add(12*time.Second))}
	if e = ch.serve(p, channel, allowed); e != nil {
		return e
	}
	status.Set("connected image_confirmed")
	return nil
}
