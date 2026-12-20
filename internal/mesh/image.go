package mesh

import (
	"bytes"
	"context"
	"crypto/cipher"
	"encoding/binary"
	"image"
	_ "image/jpeg"
	"image/png"
	"math"
	"net"
	"time"

	"golang.org/x/image/draw"
)

const clipService = "com.milink.service:universalClipboard"
const maxImage = 16 << 20

var order = binary.BigEndian

// The service socket uses a big-endian tagged group inside a selector.
func node(kind, tag uint16, data []byte) Message {
	b := order.AppendUint16(nil, kind)
	b = order.AppendUint16(b, tag)
	b = order.AppendUint32(b, uint32(len(data)))
	return append(b, data...)
}
func integer(tag uint16, v uint32) Message { return node(3, tag, order.AppendUint32(nil, v)) }
func group(sel uint16, parts ...[]byte) Message {
	return node(257, 65535, append(order.AppendUint16(nil, sel), node(256, sel, bytes.Join(parts, nil))...))
}
func value(b []byte, kind, tag uint16) []byte {
	for len(b) >= 8 {
		n := int(order.Uint32(b[4:]))
		if n < 0 || n > len(b)-8 {
			return nil
		}
		if order.Uint16(b) == kind && order.Uint16(b[2:]) == tag {
			return b[8 : 8+n]
		}
		b = b[8+n:]
	}
	return nil
}
func number(b []byte, tag uint16) uint32 {
	v := value(b, 3, tag)
	if len(v) != 4 {
		return 0
	}
	return order.Uint32(v)
}
func body(b []byte, sel uint16) []byte {
	v := value(b, 257, 65535)
	if len(v) < 2 || order.Uint16(v) != sel {
		return nil
	}
	return value(v[2:], 256, sel)
}

type stream struct {
	*Link
	box   cipher.AEAD
	until time.Time
}

func (s *Session) Pull(ctx context.Context, i *Identity, o ImageOffer) ([]byte, string, error) {
	ctx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	key := random(32)
	req := Message{}.Num(1, 1).Num(2, 4).Num(3, 0).Data(4, key).Data(5, random(32))
	user := Message{}.Num(1, 2).Text(2, "com.xiaomi.hyperConnect").Data(10, req)
	l, e := Dial(ctx, s.phone)
	if e != nil {
		return nil, "", invalid
	}
	defer l.Close()
	until, _ := ctx.Deadline()
	primary := &Session{Link: l, tx: uint64(order.Uint32(random(4))&0x7fffffff) | 1, deadline: until}
	if e = primary.open(i, s.phone, clipService, user); e != nil {
		return nil, "", e
	}
	for {
		b, e := l.next(until)
		if e != nil || b == nil {
			return nil, "", reason("port_timeout")
		}
		if b[0] == 17 {
			return nil, "", reason("port_closed")
		}
		if b[0] != 41 || len(b) < 6 || b[4] != 1 {
			continue
		}
		// HyperOS sends the routing hint in a clear kind-41 record. Only
		// the authenticated phone IP is eligible. Stream records always require
		// the fresh key delivered through the authenticated AccountPair session.
		data := b[6:]
		if b[5] != 0 {
			data, e = primary.box.Open(nil, nil, data, nil)
		}
		if e != nil || len(data) < 16 || data[0] != 16 || data[2] != 3 || data[3] != 16 || int(order.Uint16(data[4:])) != len(data) {
			return nil, "", reason("port_record")
		}
		resp := Message(data[16:])
		id, port := resp.Value(2), resp.Value(3)
		if resp.Value(1) != 1 || id == 0 || id > 0x7fffffff || port < 1024 || port > 65535 {
			return nil, "", reason("port_fields")
		}
		sock, e := Dial(ctx, Phone{Addr: &net.UDPAddr{IP: s.phone.Addr.IP, Port: int(port)}})
		if e != nil {
			return nil, "", invalid
		}
		defer sock.Close()
		ch := stream{sock, gcm(key), until}
		return ch.receive(uint32(id), o)
	}
}
func (c stream) write(b []byte) error { return c.send(Frame(129, c.box.Seal(nil, nil, b, nil))) }
func (c stream) read() ([]byte, error) {
	var assembled []byte
	var total uint16
	for idx := uint16(0); ; idx++ {
		b, e := c.raw(c.until)
		if e != nil || b == nil {
			return nil, reason("stream_timeout")
		}
		if int(order.Uint16(b[2:])) != len(b) {
			return nil, reason("stream_length")
		}
		if b[0] == 129 && b[1] == 4 && idx == 0 {
			return c.box.Open(nil, nil, b[4:], nil)
		}
		if b[0] != 130 || len(b) < 36 {
			return nil, reason("stream_header")
		}
		if b[1] != 0x58 && b[1] != 0x18 {
			return nil, reason("fragment_mode")
		}
		if idx == 0 {
			total = order.Uint16(b[6:])
		}
		if total == 0 || total > 64 || order.Uint16(b[4:]) != idx || order.Uint16(b[6:]) != total {
			return nil, reason("fragment_order")
		}
		v, e := c.box.Open(nil, nil, b[8:], nil)
		if e != nil || len(v)+len(assembled) > 128<<10 {
			return nil, reason("fragment_auth")
		}
		assembled = append(assembled, v...)
		if idx+1 == total {
			return assembled, nil
		}
	}
}
func (c stream) event(id, event uint32) error {
	return c.write(group(2, integer(0, id), integer(1, event), node(257, 2, []byte{255, 255})))
}
func (c stream) receive(channel uint32, o ImageOffer) ([]byte, string, error) {
	if c.send(group(0, integer(0, channel), integer(1, 1), integer(2, 65280))) != nil {
		return nil, "", invalid
	}
	ack, e := c.raw(c.until)
	if e != nil || number(body(ack, 4), 1) < 1024 {
		return nil, "", reason("negotiate")
	}
	request := Message{}.Num(1, 4).Data(6, Message{}.Num(1, uint64(o.Seq)).Num(2, 0))
	if c.write(group(1, node(5, 0, request))) != nil {
		return nil, "", invalid
	}
	b, e := c.read()
	if e != nil {
		return nil, "", e
	}
	offer := body(b, 2)
	if number(offer, 1) != 1 {
		return nil, "", reason("stream_offer")
	}
	id := number(offer, 0)
	meta := value(offer, 257, 2)
	if len(meta) < 2 {
		return nil, "", reason("stream_meta")
	}
	size := value(value(meta[2:], 256, 0), 4, 0)
	if len(size) != 8 || order.Uint64(size) == 0 || order.Uint64(size) > maxImage {
		return nil, "", reason("image_size")
	}
	data := make([]byte, 0, int(order.Uint64(size)))
	if c.event(id, 2) != nil {
		return nil, "", invalid
	}
	for {
		b, e = c.read()
		if e != nil {
			return nil, "", e
		}
		chunk := body(b, 3)
		off := value(chunk, 4, 1)
		v := value(chunk, 5, 3)
		if len(off) != 8 || order.Uint64(off) != uint64(len(data)) || number(chunk, 0) != id || int(number(chunk, 2)) != len(v) || len(v) > cap(data)-len(data) {
			return nil, "", reason("stream_chunk")
		}
		if len(v) == 0 {
			break
		}
		data = append(data, v...)
	}
	if len(data) != cap(data) {
		return nil, "", reason("stream_short")
	}
	cfg, format, e := image.DecodeConfig(bytes.NewReader(data))
	mime := "image/" + format
	if e != nil || cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width > 24000000/cfg.Height || (o.MIME != "image/*" && o.MIME != mime) {
		return nil, "", reason("image_format")
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, "", reason("image_decode")
	}
	// External channels publish a bitmap representation. The host
	// reserves original JPEG attachments for native transfers.
	if format == "jpeg" {
		data, err = clipboardPNG(img)
		if err != nil {
			return nil, "", reason("png_size")
		}
		mime = "image/png"
	}
	if c.event(id, 3) == nil {
		_, _ = c.raw(time.Now().Add(100 * time.Millisecond))
	}
	return data, mime, nil
}

type limitedPNG struct{ bytes.Buffer }

func (w *limitedPNG) Write(b []byte) (int, error) {
	if len(b) > maxImage-w.Len() {
		return 0, invalid
	}
	return w.Buffer.Write(b)
}

// External channels cap the complete representation at 16 MiB. Convert
// JPEG samples to 8-bit RGB explicitly so Go does not emit 16-bit PNG.
func clipboardPNG(img image.Image) ([]byte, error) {
	b := img.Bounds()
	rgb := image.NewRGBA(b)
	draw.Draw(rgb, b, img, b.Min, draw.Src)
	enc := png.Encoder{CompressionLevel: png.BestSpeed}
	var dst limitedPNG
	if err := enc.Encode(&dst, rgb); err == nil {
		return dst.Bytes(), nil
	}
	// Leave headroom for filters and DEFLATE on incompressible RGB.
	const pixels = 2560 * 1920
	ratio := math.Sqrt(float64(pixels) / float64(b.Dx()*b.Dy()))
	if ratio >= 1 {
		return nil, invalid
	}
	small := image.NewRGBA(image.Rect(0, 0, max(1, int(math.Round(float64(b.Dx())*ratio))), max(1, int(math.Round(float64(b.Dy())*ratio)))))
	draw.ApproxBiLinear.Scale(small, small.Bounds(), rgb, b, draw.Src, nil)
	dst.Reset()
	if err := enc.Encode(&dst, small); err != nil {
		return nil, err
	}
	return dst.Bytes(), nil
}
