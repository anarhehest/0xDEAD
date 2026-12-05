package dead

import (
	"bytes"
	"encoding/binary"
	"testing"
)

func TestHeaderWireSize(t *testing.T) {
	const want = 8
	if got := binary.Size(Header{}); got != want {
		t.Fatalf("wire header size changed: got %d, want %d — this breaks the protocol", got, want)
	}
}

func TestHeaderWireLayout(t *testing.T) {
	// Size alone would not catch a swap of two same-width fields
	// (e.g. Version and OpCode); compare against the exact byte layout.
	var buf bytes.Buffer
	hdr := Header{Magic: 0xDEAD, Version: 0x03, OpCode: 0x10, Length: 0x0005, Checksum: 0xABCD}
	if err := binary.Write(&buf, binary.BigEndian, hdr); err != nil {
		t.Fatal(err)
	}
	want := []byte{0xDE, 0xAD, 0x03, 0x10, 0x00, 0x05, 0xAB, 0xCD}
	if !bytes.Equal(buf.Bytes(), want) {
		t.Fatalf("wire format changed:\n  got  %X\n  want %X", buf.Bytes(), want)
	}
}

func TestCalcChecksum(t *testing.T) {
	// Known CRC-16/CCITT-FALSE test vector.
	stdVector := []byte("123456789")
	if got := CalcChecksum(stdVector); got != 0x29B1 {
		t.Errorf("CRC16('123456789') = 0x%04X, want 0x29B1", got)
	}
}

func TestCalcChecksum_DetectsSingleBitFlip(t *testing.T) {
	// CRC-16 guarantees detection of all single-bit errors for messages
	// shorter than ~2^16 bits; assert the property, not a lucky sample.
	orig := []byte("hello, 0xDEAD")
	for i := 0; i < len(orig)*8; i++ {
		bad := bytes.Clone(orig)
		bad[i/8] ^= 1 << (i % 8)
		if CalcChecksum(orig) == CalcChecksum(bad) {
			t.Fatalf("single-bit flip at bit %d not detected", i)
		}
	}
}

func TestWriteAndReadPacket_RoundTrip(t *testing.T) {
	tests := []struct {
		name    string
		op      uint8
		payload []byte
	}{
		{name: "Empty payload (PING)", op: OpPing, payload: nil},
		{name: "Text payload (ECHO)", op: OpEcho, payload: []byte("Hello 0xDEAD world!")},
		{name: "Binary payload with null bytes", op: 0x99, payload: []byte{0x00, 0xFF, 0xDE, 0xAD, 0xBE, 0xEF}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var buf bytes.Buffer
			if err := WritePacket(&buf, tc.op, tc.payload); err != nil {
				t.Fatalf("WritePacket failed: %v", err)
			}
			gotOp, gotPayload, err := ReadPacket(&buf)
			if err != nil {
				t.Fatalf("ReadPacket failed: %v", err)
			}
			if gotOp != tc.op {
				t.Errorf("got OpCode 0x%02X, want 0x%02X", gotOp, tc.op)
			}
			if !bytes.Equal(gotPayload, tc.payload) {
				t.Errorf("got payload %v, want %v", gotPayload, tc.payload)
			}
		})
	}
}

func TestReadPacket_InvalidPackets(t *testing.T) {
	t.Run("Invalid Magic Number", func(t *testing.T) {
		var buf bytes.Buffer
		hdr := Header{
			Magic:    0xBEEF,
			Version:  Version,
			OpCode:   OpPing,
			Length:   0,
			Checksum: CalcChecksum(nil),
		}
		_ = binary.Write(&buf, binary.BigEndian, hdr)
		if _, _, err := ReadPacket(&buf); err == nil {
			t.Error("expected error for invalid magic number, got nil")
		}
	})

	t.Run("Invalid Protocol Version", func(t *testing.T) {
		var buf bytes.Buffer
		hdr := Header{
			Magic:    Magic,
			Version:  0x99,
			OpCode:   OpPing,
			Length:   0,
			Checksum: CalcChecksum(nil),
		}
		_ = binary.Write(&buf, binary.BigEndian, hdr)
		if _, _, err := ReadPacket(&buf); err == nil {
			t.Error("expected error for invalid protocol version, got nil")
		}
	})

	t.Run("Corrupted payload (Checksum mismatch)", func(t *testing.T) {
		var buf bytes.Buffer
		_ = WritePacket(&buf, OpEcho, []byte("secret message"))
		raw := buf.Bytes()
		raw[len(raw)-1] ^= 0xFF
		if _, _, err := ReadPacket(bytes.NewReader(raw)); err == nil {
			t.Error("expected checksum mismatch error, got nil")
		}
	})

	t.Run("Truncated stream (Unexpected EOF)", func(t *testing.T) {
		var buf bytes.Buffer
		_ = WritePacket(&buf, OpEcho, []byte("long payload data"))
		raw := buf.Bytes()
		truncated := raw[:len(raw)-5]
		if _, _, err := ReadPacket(bytes.NewReader(truncated)); err == nil {
			t.Error("expected error on truncated packet, got nil")
		}
	})
}

func TestReadPacket_HeaderCorruption(t *testing.T) {
	// build returns a serialized ECHO/"hello" packet
	// (8-byte header + 5-byte payload).
	build := func() []byte {
		var buf bytes.Buffer
		_ = WritePacket(&buf, OpEcho, []byte("hello"))
		return bytes.Clone(buf.Bytes())
	}

	t.Run("Corrupted OpCode", func(t *testing.T) {
		raw := build()
		raw[3] ^= 0xFF
		if _, _, err := ReadPacket(bytes.NewReader(raw)); err == nil {
			t.Fatal("expected error after flipping OpCode, got nil")
		}
	})

	// Flipping the high byte of Length grows it to 0xFF05; ReadFull
	// hits EOF before CRC is even checked. Still a valid rejection path.
	t.Run("Corrupted Length (larger → EOF)", func(t *testing.T) {
		raw := build()
		raw[4] ^= 0xFF
		if _, _, err := ReadPacket(bytes.NewReader(raw)); err == nil {
			t.Fatal("expected error after enlarging Length, got nil")
		}
	})

	// The key case for v2: Length shrunk to 3, ReadFull succeeds on
	// "hel", and only the header-CRC catches the desync.
	t.Run("Corrupted Length (smaller → CRC catches)", func(t *testing.T) {
		raw := build()
		raw[5] = 0x03
		if _, _, err := ReadPacket(bytes.NewReader(raw)); err == nil {
			t.Fatal("expected checksum mismatch after shrinking Length, got nil")
		}
	})
}
