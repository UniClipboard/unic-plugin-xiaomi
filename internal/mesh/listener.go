package mesh

import (
	"context"
	"encoding/hex"
	"net"
	"strconv"
	"time"

	"github.com/grandcat/zeroconf"
)

// Only advertise on the interface used by the authenticated phone. A phone
// can open a fresh Lyra link instead of multiplexing onto the original one.
type listener struct {
	socket  *net.UDPConn
	service *zeroconf.Server
}

func (s *Session) listen(i *Identity) error {
	if s.listener != nil {
		return nil
	}
	ip := s.socket.LocalAddr().(*net.UDPAddr).IP
	if ip.IsLoopback() {
		return nil
	}
	interfaces, e := net.Interfaces()
	if e != nil {
		return invalid
	}
	for _, iface := range interfaces {
		addrs, _ := iface.Addrs()
		for _, addr := range addrs {
			network, ok := addr.(*net.IPNet)
			if !ok || !network.IP.Equal(ip) {
				continue
			}
			sock, e := net.ListenUDP("udp4", &net.UDPAddr{IP: ip})
			if e != nil {
				return invalid
			}
			did := short(i.DID)
			id, _ := hex.DecodeString(did)
			a := append([]byte{0, 65, 14}, id...)
			a = append(a, hash([]byte(i.User))[:2]...)
			a = append(a, 0, 8, 217, 37, 55, 1, 3, 0, 2, 0, 10, 3, 1)
			a = order.AppendUint16(a, uint16(sock.LocalAddr().(*net.UDPAddr).Port))
			a = append(a, 1, 1, 128, 2, 12)
			a = append(a, "UniClipboard"...)
			txt := []string{"AppData=" + b64.EncodeToString(a), "MediumType=256", "TS=" + strconv.FormatInt(time.Now().UnixMilli(), 10)}
			srv, e := zeroconf.RegisterProxy(did, "_lyra-mdns._udp", "local.", 5353, did+".local.", []string{ip.String()}, txt, []net.Interface{iface})
			if e != nil {
				sock.Close()
				return invalid
			}
			s.listener = &listener{sock, srv}
			return nil
		}
	}
	return invalid
}
func (s *Session) clearImage() {
	s.published = nil
	if s.listener != nil {
		s.listener.service.Shutdown()
		s.listener.socket.Close()
		s.listener = nil
	}
}
func (s *Session) Close() { s.clearImage(); s.Link.Close() }

func (s *Session) Accept(ctx context.Context, i *Identity, allowed func() bool, status *Status) error {
	if s.listener == nil || s.published == nil {
		return nil
	}
	sock := s.listener.socket
	var packet [4096]byte
	sock.SetReadDeadline(time.Now().Add(time.Millisecond))
	n, addr, e := sock.ReadFromUDP(packet[:])
	if e != nil || !addr.IP.Equal(s.phone.Addr.IP) {
		return nil
	}
	l := link(ctx, sock, addr)
	defer l.stop()
	if l.k.Input(packet[:n], 0, true) != 0 {
		return invalid
	}
	until := minTime(s.published.until, time.Now().Add(3*time.Second))
	b, e := l.next(until)
	if e != nil || b == nil || b[0] != 9 {
		return reason("image_hello")
	}
	inner := b[4:].Get(2).Get(2)
	if inner.Value(2) != 1 || string(inner.Get(3).Get(2).Get(2)) != i.PeerAdvert {
		return reason("image_peer")
	}
	if l.send(i.hello(true)) != nil {
		return invalid
	}
	status.Set("connected image_link")
	b, e = l.next(until)
	if e != nil || b == nil || b[0] != 17 {
		return reason("image_offer")
	}
	session := Session{Link: l, phone: s.phone, published: s.published, Offer: b[4:].Get(2).Get(1), local: 1}
	return session.Serve(ctx, i, allowed, status)
}
