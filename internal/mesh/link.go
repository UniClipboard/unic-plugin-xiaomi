package mesh

import (
	"context"
	"encoding/binary"
	"net"
	"time"

	kcp "github.com/xtaci/kcp-go/v5"
)

// Keep KCP in message mode. UDPSession.Write splits a large envelope into
// independent messages, while Lyra expects descending fragment numbers.
type Link struct {
	socket *net.UDPConn
	k      *kcp.KCP
	err    error
	stop   func() bool
	done   chan struct{}
}

func Dial(ctx context.Context, p Phone) (*Link, error) {
	socket, e := net.DialUDP("udp4", nil, p.Addr)
	if e != nil {
		return nil, invalid
	}
	l := &Link{socket: socket, done: make(chan struct{})}
	l.stop = context.AfterFunc(ctx, func() { socket.Close(); close(l.done) })
	l.k = kcp.NewKCP(0x12345678, func(buf []byte, n int) {
		if l.err == nil {
			_, l.err = socket.Write(buf[:n])
		}
	})
	l.k.SetMtu(1400)
	l.k.NoDelay(1, 10, 2, 1)
	l.k.WndSize(64, 64)
	return l, nil
}

func (l *Link) Close() {
	if l.stop() {
		l.socket.Close()
	} else {
		<-l.done
	}
}

func (l *Link) send(b []byte) error {
	if l.k.WaitSnd() > 32 || l.k.Send(b) != 0 {
		return invalid
	}
	l.k.Update()
	return l.err
}

func (l *Link) next(deadline time.Time) (Message, error) {
	b, e := l.raw(deadline)
	if b != nil && (b[1] != 4 || int(binary.BigEndian.Uint16(b[2:])) != len(b) || len(b) > 16384) {
		return nil, invalid
	}
	return b, e
}
func (l *Link) raw(deadline time.Time) (Message, error) {
	var datagram [4096]byte
	for time.Now().Before(deadline) {
		l.k.Update()
		if l.err != nil {
			return nil, invalid
		}
		if n := l.k.PeekSize(); n >= 0 {
			if n < 4 || n > 65535 {
				return nil, invalid
			}
			b := make(Message, n)
			if l.k.Recv(b) != n {
				return nil, invalid
			}
			return b, nil
		}
		l.socket.SetReadDeadline(minTime(deadline, time.Now().Add(50*time.Millisecond)))
		n, e := l.socket.Read(datagram[:])
		if e != nil {
			if ne, ok := e.(net.Error); ok && ne.Timeout() {
				continue
			}
			return nil, invalid
		}
		if l.k.Input(datagram[:n], kcp.IKCP_PACKET_REGULAR, true) != 0 {
			return nil, invalid
		}
	}
	return nil, nil
}

func minTime(a, b time.Time) time.Time {
	if a.Before(b) {
		return a
	}
	return b
}

func (l *Link) keepalive(echo uint64) error {
	counter := Message{}.Num(1, uint64(time.Now().UnixMilli())&0xffffffff)
	if echo == 0 {
		counter = counter.Num(2, 1)
	} else {
		counter = counter.Num(2, 2).Num(3, echo)
	}
	return l.send(Frame(9, Message{}.Data(2, Message{}.Data(2, Message{}.Num(2, 4).Data(6, counter)))))
}
