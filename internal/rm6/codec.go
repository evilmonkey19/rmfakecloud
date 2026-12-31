package rm6

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"math"
)

const (
	tagID    = 0xF
	tagLen4  = 0xC
	tagByte8 = 0x8
	tagByte4 = 0x4
	tagByte1 = 0x1
)

var ErrBadHeader = errors.New("rm6: unknown header")

type decoder struct {
	data []byte
	pos  int
}

func (d *decoder) rem() int { return len(d.data) - d.pos }

func (d *decoder) bytes(n int) ([]byte, error) {
	if n < 0 || d.rem() < n {
		return nil, fmt.Errorf("rm6: unexpected EOF at %d (need %d, have %d)", d.pos, n, d.rem())
	}
	b := d.data[d.pos : d.pos+n]
	d.pos += n
	return b, nil
}

func (d *decoder) u8() (byte, error) {
	b, err := d.bytes(1)
	if err != nil {
		return 0, err
	}
	return b[0], nil
}

func (d *decoder) bool() (bool, error) {
	b, err := d.u8()
	return b != 0, err
}

func (d *decoder) u16() (uint16, error) {
	b, err := d.bytes(2)
	if err != nil {
		return 0, err
	}
	return binary.LittleEndian.Uint16(b), nil
}

func (d *decoder) u32() (uint32, error) {
	b, err := d.bytes(4)
	if err != nil {
		return 0, err
	}
	return binary.LittleEndian.Uint32(b), nil
}

func (d *decoder) f32() (float32, error) {
	v, err := d.u32()
	return math.Float32frombits(v), err
}

func (d *decoder) f64() (float64, error) {
	b, err := d.bytes(8)
	if err != nil {
		return 0, err
	}
	return math.Float64frombits(binary.LittleEndian.Uint64(b)), nil
}

func (d *decoder) varuint() (uint64, error) {
	var result uint64
	var shift uint
	for {
		b, err := d.u8()
		if err != nil {
			return 0, err
		}
		result |= uint64(b&0x7f) << shift
		if b&0x80 == 0 {
			return result, nil
		}
		shift += 7
		if shift >= 64 {
			return 0, errors.New("rm6: varuint overflow")
		}
	}
}

func (d *decoder) crdtID() (CrdtId, error) {
	part1, err := d.u8()
	if err != nil {
		return CrdtId{}, err
	}
	part2, err := d.varuint()
	if err != nil {
		return CrdtId{}, err
	}
	return CrdtId{Part1: part1, Part2: part2}, nil
}

func (d *decoder) peekTag() (int, int, error) {
	pos := d.pos
	x, err := d.varuint()
	if err != nil {
		return 0, 0, err
	}
	d.pos = pos
	return int(x >> 4), int(x & 0xf), nil
}

func (d *decoder) checkTag(index, typ int) bool {
	i, t, err := d.peekTag()
	return err == nil && i == index && t == typ
}

func (d *decoder) readTag(index, typ int) error {
	x, err := d.varuint()
	if err != nil {
		return err
	}
	gotIndex, gotType := int(x>>4), int(x&0xf)
	if gotIndex != index || gotType != typ {
		return fmt.Errorf("rm6: expected tag %d/0x%X, got %d/0x%X at %d", index, typ, gotIndex, gotType, d.pos)
	}
	return nil
}

func (d *decoder) readID(index int) (CrdtId, error) {
	if err := d.readTag(index, tagID); err != nil {
		return CrdtId{}, err
	}
	return d.crdtID()
}

func (d *decoder) readBool(index int) (bool, error) {
	if err := d.readTag(index, tagByte1); err != nil {
		return false, err
	}
	return d.bool()
}

func (d *decoder) readByte(index int) (byte, error) {
	if err := d.readTag(index, tagByte1); err != nil {
		return 0, err
	}
	return d.u8()
}

func (d *decoder) readInt(index int) (uint32, error) {
	if err := d.readTag(index, tagByte4); err != nil {
		return 0, err
	}
	return d.u32()
}

func (d *decoder) readFloat(index int) (float32, error) {
	if err := d.readTag(index, tagByte4); err != nil {
		return 0, err
	}
	return d.f32()
}

func (d *decoder) readDouble(index int) (float64, error) {
	if err := d.readTag(index, tagByte8); err != nil {
		return 0, err
	}
	return d.f64()
}

func (d *decoder) readIntOptional(index int) (*uint32, error) {
	if !d.checkTag(index, tagByte4) {
		return nil, nil
	}
	v, err := d.readInt(index)
	if err != nil {
		return nil, err
	}
	return &v, nil
}

func (d *decoder) readSubblock(index int) (*decoder, error) {
	if err := d.readTag(index, tagLen4); err != nil {
		return nil, err
	}
	n, err := d.u32()
	if err != nil {
		return nil, err
	}
	b, err := d.bytes(int(n))
	if err != nil {
		return nil, err
	}
	return &decoder{data: b}, nil
}

func (d *decoder) hasSubblock(index int) bool {
	if d.rem() <= 0 {
		return false
	}
	return d.checkTag(index, tagLen4)
}

func (d *decoder) readString(index int) (string, error) {
	sub, err := d.readSubblock(index)
	if err != nil {
		return "", err
	}
	n, err := sub.varuint()
	if err != nil {
		return "", err
	}
	ascii, err := sub.bool()
	if err != nil {
		return "", err
	}
	if !ascii {
		return "", errors.New("rm6: non-ascii string flag")
	}
	b, err := sub.bytes(int(n))
	if err != nil {
		return "", err
	}
	return string(b), nil
}

func (d *decoder) readStringWithFormat(index int) (string, *int, error) {
	sub, err := d.readSubblock(index)
	if err != nil {
		return "", nil, err
	}
	n, err := sub.varuint()
	if err != nil {
		return "", nil, err
	}
	ascii, err := sub.bool()
	if err != nil {
		return "", nil, err
	}
	if !ascii {
		return "", nil, errors.New("rm6: non-ascii string flag")
	}
	b, err := sub.bytes(int(n))
	if err != nil {
		return "", nil, err
	}
	var fmtPtr *int
	if sub.checkTag(2, tagByte4) {
		v, err := sub.readInt(2)
		if err != nil {
			return "", nil, err
		}
		x := int(v)
		fmtPtr = &x
	}
	return string(b), fmtPtr, nil
}

func (d *decoder) readLwwBool(index int) (Lww[bool], error) {
	sub, err := d.readSubblock(index)
	if err != nil {
		return Lww[bool]{}, err
	}
	ts, err := sub.readID(1)
	if err != nil {
		return Lww[bool]{}, err
	}
	v, err := sub.readBool(2)
	if err != nil {
		return Lww[bool]{}, err
	}
	return Lww[bool]{Timestamp: ts, Value: v}, nil
}

func (d *decoder) readLwwByte(index int) (Lww[uint8], error) {
	sub, err := d.readSubblock(index)
	if err != nil {
		return Lww[uint8]{}, err
	}
	ts, err := sub.readID(1)
	if err != nil {
		return Lww[uint8]{}, err
	}
	v, err := sub.readByte(2)
	if err != nil {
		return Lww[uint8]{}, err
	}
	return Lww[uint8]{Timestamp: ts, Value: v}, nil
}

func (d *decoder) readLwwFloat(index int) (Lww[float32], error) {
	sub, err := d.readSubblock(index)
	if err != nil {
		return Lww[float32]{}, err
	}
	ts, err := sub.readID(1)
	if err != nil {
		return Lww[float32]{}, err
	}
	v, err := sub.readFloat(2)
	if err != nil {
		return Lww[float32]{}, err
	}
	return Lww[float32]{Timestamp: ts, Value: v}, nil
}

func (d *decoder) readLwwID(index int) (Lww[CrdtId], error) {
	sub, err := d.readSubblock(index)
	if err != nil {
		return Lww[CrdtId]{}, err
	}
	ts, err := sub.readID(1)
	if err != nil {
		return Lww[CrdtId]{}, err
	}
	v, err := sub.readID(2)
	if err != nil {
		return Lww[CrdtId]{}, err
	}
	return Lww[CrdtId]{Timestamp: ts, Value: v}, nil
}

func (d *decoder) readLwwString(index int) (Lww[string], error) {
	sub, err := d.readSubblock(index)
	if err != nil {
		return Lww[string]{}, err
	}
	ts, err := sub.readID(1)
	if err != nil {
		return Lww[string]{}, err
	}
	v, err := sub.readString(2)
	if err != nil {
		return Lww[string]{}, err
	}
	return Lww[string]{Timestamp: ts, Value: v}, nil
}

func (d *decoder) readIntPair(index int) (*[2]uint32, error) {
	sub, err := d.readSubblock(index)
	if err != nil {
		return nil, err
	}
	a, err := sub.u32()
	if err != nil {
		return nil, err
	}
	b, err := sub.u32()
	if err != nil {
		return nil, err
	}
	return &[2]uint32{a, b}, nil
}

func (d *decoder) readColorOptional(index int) (*RGBA, error) {
	if !d.checkTag(index, tagByte4) {
		return nil, nil
	}
	packed, err := d.readInt(index)
	if err != nil {
		return nil, err
	}
	return &RGBA{
		R: uint8((packed >> 16) & 0xff),
		G: uint8((packed >> 8) & 0xff),
		B: uint8(packed & 0xff),
		A: uint8((packed >> 24) & 0xff),
	}, nil
}

type encoder struct {
	w *bytes.Buffer
}

func newEncoder() *encoder { return &encoder{w: &bytes.Buffer{}} }

func (e *encoder) u8(v byte) error { return e.w.WriteByte(v) }
func (e *encoder) bool(v bool) error {
	if v {
		return e.u8(1)
	}
	return e.u8(0)
}
func (e *encoder) u16(v uint16) error {
	var b [2]byte
	binary.LittleEndian.PutUint16(b[:], v)
	_, err := e.w.Write(b[:])
	return err
}
func (e *encoder) u32(v uint32) error {
	var b [4]byte
	binary.LittleEndian.PutUint32(b[:], v)
	_, err := e.w.Write(b[:])
	return err
}
func (e *encoder) f32(v float32) error { return e.u32(math.Float32bits(v)) }
func (e *encoder) f64(v float64) error {
	var b [8]byte
	binary.LittleEndian.PutUint64(b[:], math.Float64bits(v))
	_, err := e.w.Write(b[:])
	return err
}
func (e *encoder) varuint(v uint64) error {
	var b [10]byte
	n := 0
	for {
		c := byte(v & 0x7f)
		v >>= 7
		if v != 0 {
			c |= 0x80
		}
		b[n] = c
		n++
		if v == 0 {
			break
		}
	}
	_, err := e.w.Write(b[:n])
	return err
}
func (e *encoder) crdtID(c CrdtId) error {
	if err := e.u8(c.Part1); err != nil {
		return err
	}
	return e.varuint(c.Part2)
}
func (e *encoder) tag(index, typ int) error {
	return e.varuint(uint64(index)<<4 | uint64(typ))
}
func (e *encoder) writeID(index int, c CrdtId) error {
	if err := e.tag(index, tagID); err != nil {
		return err
	}
	return e.crdtID(c)
}
func (e *encoder) writeBool(index int, v bool) error {
	if err := e.tag(index, tagByte1); err != nil {
		return err
	}
	return e.bool(v)
}
func (e *encoder) writeByte(index int, v byte) error {
	if err := e.tag(index, tagByte1); err != nil {
		return err
	}
	return e.u8(v)
}
func (e *encoder) writeInt(index int, v uint32) error {
	if err := e.tag(index, tagByte4); err != nil {
		return err
	}
	return e.u32(v)
}
func (e *encoder) writeFloat(index int, v float32) error {
	if err := e.tag(index, tagByte4); err != nil {
		return err
	}
	return e.f32(v)
}
func (e *encoder) writeDouble(index int, v float64) error {
	if err := e.tag(index, tagByte8); err != nil {
		return err
	}
	return e.f64(v)
}
func (e *encoder) writeColor(index int, c RGBA) error {
	packed := uint32(c.B) | uint32(c.G)<<8 | uint32(c.R)<<16 | uint32(c.A)<<24
	return e.writeInt(index, packed)
}
func (e *encoder) subblock(index int, fn func(*encoder) error) error {
	child := newEncoder()
	if err := fn(child); err != nil {
		return err
	}
	if err := e.tag(index, tagLen4); err != nil {
		return err
	}
	if err := e.u32(uint32(child.w.Len())); err != nil {
		return err
	}
	_, err := e.w.Write(child.w.Bytes())
	return err
}
func (e *encoder) writeString(index int, s string) error {
	return e.subblock(index, func(c *encoder) error {
		if err := c.varuint(uint64(len(s))); err != nil {
			return err
		}
		if err := c.bool(true); err != nil {
			return err
		}
		_, err := c.w.WriteString(s)
		return err
	})
}
func (e *encoder) writeStringWithFormat(index int, s string, format int) error {
	return e.subblock(index, func(c *encoder) error {
		if err := c.varuint(uint64(len(s))); err != nil {
			return err
		}
		if err := c.bool(true); err != nil {
			return err
		}
		if _, err := c.w.WriteString(s); err != nil {
			return err
		}
		return c.writeInt(2, uint32(format))
	})
}
func (e *encoder) writeLwwBool(index int, v Lww[bool]) error {
	return e.subblock(index, func(c *encoder) error {
		if err := c.writeID(1, v.Timestamp); err != nil {
			return err
		}
		return c.writeBool(2, v.Value)
	})
}
func (e *encoder) writeLwwByte(index int, v Lww[uint8]) error {
	return e.subblock(index, func(c *encoder) error {
		if err := c.writeID(1, v.Timestamp); err != nil {
			return err
		}
		return c.writeByte(2, v.Value)
	})
}
func (e *encoder) writeLwwFloat(index int, v Lww[float32]) error {
	return e.subblock(index, func(c *encoder) error {
		if err := c.writeID(1, v.Timestamp); err != nil {
			return err
		}
		return c.writeFloat(2, v.Value)
	})
}
func (e *encoder) writeLwwID(index int, v Lww[CrdtId]) error {
	return e.subblock(index, func(c *encoder) error {
		if err := c.writeID(1, v.Timestamp); err != nil {
			return err
		}
		return c.writeID(2, v.Value)
	})
}
func (e *encoder) writeLwwString(index int, v Lww[string]) error {
	return e.subblock(index, func(c *encoder) error {
		if err := c.writeID(1, v.Timestamp); err != nil {
			return err
		}
		return c.writeString(2, v.Value)
	})
}
func (e *encoder) writeIntPair(index int, v [2]uint32) error {
	return e.subblock(index, func(c *encoder) error {
		if err := c.u32(v[0]); err != nil {
			return err
		}
		return c.u32(v[1])
	})
}
