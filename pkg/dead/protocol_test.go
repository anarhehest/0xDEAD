package dead

import (
	"bytes"
	"encoding/binary"
	"testing"
)

func TestCalcChecksum(t *testing.T) {
	stdVector := []byte("123456789")
	if got := CalcChecksum(stdVector); got != 0x29B1 {
		t.Errorf("CRC16('123456789') = 0x%04X, want 0x29B1", got)
	}

	if CalcChecksum([]byte("ab")) == CalcChecksum([]byte("ba")) {
		t.Error("checksum collision detected: 'ab' and 'ba' produced identical checksums")
	}
}

func TestWriteAndReadPacket_RoundTrip(t *testing.T) {
	tests := []struct {
		name    string
		op      uint8
		payload []byte
	}{
		{
			name:    "Empty payload (PING)",
			op:      OpPing,
			payload: nil,
		},
		{
			name:    "Text payload (ECHO)",
			op:      OpEcho,
			payload: []byte("Hello 0xDEAD world!"),
		},
		{
			name:    "Binary payload with null bytes",
			op:      0x99,
			payload: []byte{0x00, 0xFF, 0xDE, 0xAD, 0xBE, 0xEF},
		},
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
			t.Error("expected error for invalid checsum, got nil")
		}
	})

	t.Run("Currupted payload (Checksum mismatch)", func(t *testing.T) {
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
