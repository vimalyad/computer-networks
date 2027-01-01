// Package protocol implements the experimental bcurl binary protocol v1.
package protocol

import (
	"encoding/binary"
	"fmt"
	"io"
)

const (
	Version         = 1
	FrameHeaderSize = 8
	MaxFramePayload = 1 << 20

	TypeRequest         byte = 1
	TypeResponseHeaders byte = 2
	TypeData            byte = 3
	FlagEnd             byte = 1
)

type Frame struct {
	Type    byte
	Flags   byte
	Payload []byte
}

func (f Frame) KnownType() bool {
	return f.Type == TypeRequest || f.Type == TypeResponseHeaders || f.Type == TypeData
}

func (f Frame) Name() string {
	switch f.Type {
	case TypeRequest:
		return "REQUEST"
	case TypeResponseHeaders:
		return "RESPONSE_HEADERS"
	case TypeData:
		return "DATA"
	default:
		return fmt.Sprintf("UNKNOWN(0x%02x)", f.Type)
	}
}

func (f Frame) validate() error {
	if len(f.Payload) > MaxFramePayload {
		return fmt.Errorf("frame payload exceeds %d bytes", MaxFramePayload)
	}
	if f.KnownType() && f.Flags & ^FlagEnd != 0 {
		return fmt.Errorf("%s frame has unsupported flags 0x%02x", f.Name(), f.Flags)
	}
	return nil
}

func (f Frame) MarshalBinary() ([]byte, error) {
	if err := f.validate(); err != nil {
		return nil, err
	}
	wire := make([]byte, FrameHeaderSize+len(f.Payload))
	binary.BigEndian.PutUint32(wire[:4], uint32(len(f.Payload)))
	wire[4], wire[5], wire[6] = f.Type, f.Flags, Version
	copy(wire[FrameHeaderSize:], f.Payload)
	return wire, nil
}

// ReadFrame reads exactly one frame, independently of TCP read boundaries.
// Unknown types retain their payload and flags so callers can trace then skip them.
func ReadFrame(r io.Reader) (Frame, error) {
	var header [FrameHeaderSize]byte
	if _, err := io.ReadFull(r, header[:]); err != nil {
		return Frame{}, fmt.Errorf("read frame header: %w", err)
	}
	length := binary.BigEndian.Uint32(header[:4])
	if length > MaxFramePayload {
		return Frame{}, fmt.Errorf("frame payload length %d exceeds %d bytes", length, MaxFramePayload)
	}
	if header[6] != Version {
		return Frame{}, fmt.Errorf("unsupported protocol version %d", header[6])
	}
	if header[7] != 0 {
		return Frame{}, fmt.Errorf("reserved header byte must be zero")
	}
	f := Frame{Type: header[4], Flags: header[5]}
	if err := f.validate(); err != nil {
		return Frame{}, err
	}
	f.Payload = make([]byte, int(length))
	if _, err := io.ReadFull(r, f.Payload); err != nil {
		return Frame{}, fmt.Errorf("read %s payload: %w", f.Name(), err)
	}
	return f, nil
}

// WriteAll handles writers that accept only part of a buffer.
func WriteAll(w io.Writer, data []byte) error {
	for len(data) > 0 {
		n, err := w.Write(data)
		if n < 0 || n > len(data) {
			return fmt.Errorf("writer returned invalid byte count %d", n)
		}
		data = data[n:]
		if err != nil {
			return err
		}
		if n == 0 {
			return io.ErrNoProgress
		}
	}
	return nil
}

func WriteFrame(w io.Writer, f Frame) error {
	wire, err := f.MarshalBinary()
	if err != nil {
		return err
	}
	return WriteAll(w, wire)
}
