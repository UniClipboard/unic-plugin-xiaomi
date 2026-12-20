package mesh

import (
	"encoding/binary"
	"unicode/utf8"

	w "google.golang.org/protobuf/encoding/protowire"
)

const Limit = 3072

type Message []byte

func (m Message) Num(n w.Number, v uint64) Message {
	return w.AppendVarint(w.AppendTag(m, n, w.VarintType), v)
}

func (m Message) Data(n w.Number, v []byte) Message {
	return w.AppendBytes(w.AppendTag(m, n, w.BytesType), v)
}

func (m Message) Text(n w.Number, v string) Message { return m.Data(n, []byte(v)) }

func (m Message) field(n w.Number, t w.Type) []byte {
	for len(m) > 0 {
		f, typ, k := w.ConsumeTag(m)
		if k < 0 {
			return nil
		}
		m = m[k:]
		l := w.ConsumeFieldValue(f, typ, m)
		if l < 0 {
			return nil
		}
		if n == f && typ == t {
			return m[:l]
		}
		m = m[l:]
	}
	return nil
}

func (m Message) Get(n w.Number) Message { v, _ := w.ConsumeBytes(m.field(n, w.BytesType)); return v }

func (m Message) Value(n w.Number) uint64 {
	v, _ := w.ConsumeVarint(m.field(n, w.VarintType))
	return v
}

func Frame(kind byte, b Message) Message {
	return append(binary.BigEndian.AppendUint16([]byte{kind, 4}, uint16(len(b)+4)), b...)
}

func Valid(b []byte) bool { return len(b) > 0 && len(b) <= Limit && utf8.Valid(b) }

func Clipboard(seq byte, b []byte) Message {
	t := binary.AppendUvarint([]byte{0, 2, 32 | seq&15, seq << 1, 236}, uint64(len(b)))
	return Message{1}.Num(1, 4).Data(8, Message{}.Data(1, append(t, b...)))
}

func Plain(b Message) []byte { v, _ := parseClip(b); return v }

type ImageOffer struct {
	Seq  byte
	MIME string
}

func parseClip(b Message) ([]byte, *ImageOffer) {
	if len(b) < 2 || b[0] != 1 || b[1:].Value(1) != 4 {
		return nil, nil
	}
	t := b[1:].Get(8).Get(1)
	if len(t) < 2 || t[0] != 0 {
		return nil, nil
	}
	for t = t[1:]; len(t) >= 2; {
		id, n := t[0], int(t[1]>>4)
		t = t[2:]
		if id == 255 {
			n = 0
		}
		if len(t) < n {
			return nil, nil
		}
		base := t[:n]
		t = t[n:]
		l, k := binary.Uvarint(t)
		if k <= 0 || k > 2 || l > uint64(len(t)-k) {
			return nil, nil
		}
		t = t[k:]
		if id == 2 && n == 2 && base[0]&1 == 0 && (base[1] == 236 || base[1] == 189) && Valid(t[:l]) {
			return t[:l], nil
		}
		if id == 2 && n == 2 && base[0]&1 == 1 {
			var mime string
			switch base[1] {
			case 155:
				mime = "image/jpeg"
			case 157:
				mime = "image/png"
			case 238, 240:
				mime = "image/*"
			default:
				return nil, nil
			}
			return nil, &ImageOffer{base[0] >> 1, mime}
		}
		t = t[l:]
	}
	return nil, nil
}
