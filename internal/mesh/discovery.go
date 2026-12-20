package mesh

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"github.com/miekg/dns"
	"net"
	"strings"
	"syscall"
	"time"

	"github.com/grandcat/zeroconf"
)

type Phone struct {
	ID   string
	Addr *net.UDPAddr
}

func (i *Identity) Advert(data string, ip net.IP) (Phone, error) {
	b, e := b64.DecodeString(data)
	if e != nil || len(b) < 9 || !bytes.Equal(b[:3], []byte{2, 65, 1}) {
		return Phone{}, reason("header")
	}
	if !bytes.Equal(b[7:9], hash([]byte(i.User))[:2]) {
		return Phone{}, reason("account_mismatch")
	}
	id := fmt.Sprintf("%X", b[3:7])
	if i.Peer != "" && short(i.Peer) != id {
		return Phone{}, reason("peer_mismatch")
	}
	var port int
	for b = b[9:]; len(b) > 0; {
		if len(b) < 2 || int(b[1])+2 > len(b) {
			return Phone{}, invalid
		}
		tag, n := b[0], int(b[1])
		v := b[2 : n+2]
		b = b[n+2:]
		if tag == 0 && n == 0 {
			break
		}
		if tag == 10 {
			if n != 3 || v[0] != 1 || port != 0 {
				return Phone{}, invalid
			}
			port = int(binary.BigEndian.Uint16(v[1:]))
		}
	}
	if port == 0 {
		return Phone{}, invalid
	}
	return Phone{id, &net.UDPAddr{IP: ip, Port: port}}, nil
}

func Discover(ctx context.Context, i *Identity) (Phone, error) {
	ctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	resolver, e := zeroconf.NewResolver(zeroconf.SelectIPTraffic(zeroconf.IPv4))
	if e != nil {
		return Phone{}, reason("resolver")
	}
	entries := make(chan *zeroconf.ServiceEntry, 16)
	if resolver.Browse(ctx, "_lyra-mdns._udp", "local.", entries) != nil {
		return Phone{}, reason("browse")
	}
	probe := queryLyra(ctx)
	var found Phone
	var rejection error = reason("no_records")
	ambiguous := false
	for entry := range entries {
		rejection = reason("no_ipv4")
		for _, ip := range entry.AddrIPv4 {
			if !ip.IsPrivate() && !ip.IsLinkLocalUnicast() {
				continue
			}
			rejection = reason("no_app_data")
			for _, txt := range entry.Text {
				if value, ok := strings.CutPrefix(txt, "AppData="); ok {
					p, e := i.Advert(value, ip)
					if e != nil {
						rejection = e
						continue
					}
					if !strings.EqualFold(entry.Instance, p.ID) {
						rejection = reason("instance_mismatch")
						continue
					}
					if found.ID != "" && found.ID != p.ID {
						ambiguous = true
					}
					found = p
				}
			}
		}
	}
	if ambiguous {
		return Phone{}, reason("multiple_devices")
	}
	if found.ID == "" {
		if rejection == reason("no_records") && probe != nil {
			return Phone{}, probe
		}
		return Phone{}, rejection
	}
	return found, nil
}

// zeroconf discards per-interface write errors. Check the default route
// independently, without using a unicast reply to select a peer.
func queryLyra(ctx context.Context) error {
	c, e := net.ListenUDP("udp4", nil)
	if e != nil {
		return reason("query_socket")
	}
	defer c.Close()
	m := new(dns.Msg)
	m.SetQuestion("_lyra-mdns._udp.local.", dns.TypePTR)
	m.RecursionDesired = false
	m.Question[0].Qclass |= 1 << 15
	b, e := m.Pack()
	if e != nil {
		return reason("query_format")
	}
	if deadline, ok := ctx.Deadline(); ok {
		c.SetWriteDeadline(deadline)
	}
	_, e = c.WriteToUDP(b, &net.UDPAddr{IP: net.IPv4(224, 0, 0, 251), Port: 5353})
	switch {
	case e == nil:
		return nil
	case errors.Is(e, syscall.EACCES), errors.Is(e, syscall.EPERM):
		return reason("query_denied")
	case errors.Is(e, syscall.EHOSTUNREACH), errors.Is(e, syscall.ENETUNREACH):
		return reason("query_unreachable")
	default:
		return reason("query_write")
	}
}
