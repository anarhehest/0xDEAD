package dead

import (
	"encoding/binary"
	"errors"
	"io"
)

const headerPrefixLen = 6

const (
	DefaultPort = 0xDEAD // 57005
	Magic       = 0xDEAD
	Version     = 0x02

	OpPing    uint8 = 0x01
	OpPong    uint8 = 0x02
	OpEcho    uint8 = 0x10
	OpFortune uint8 = 0x42
	OpError   uint8 = 0xEE
	OpBye     uint8 = 0xFF
)

// Header is the fixed-size (8-byte) wire header.
//
// Wire layout (Big-Endian):
//
//	offset 0: Magic    uint16  // 0xDEAD
//	offset 2: Version  uint8   // 0x02
//	offset 3: OpCode   uint8
//	offset 4: Length   uint16  // payload length in bytes, ≤ 0xFFFF
//	offset 6: Checksum uint16  // CRC-16/CCITT-FALSE over prefix[0:6] || payload
//
// DO NOT REORDER FIELDS: binary.Write serializes in declaration order,
// and the wire format is part of the protocol contract.
type Header struct {
	Magic    uint16
	Version  uint8
	OpCode   uint8
	Length   uint16
	Checksum uint16
}

func crc16Update(crc uint16, data []byte) uint16 {
	for _, b := range data {
		crc ^= uint16(b) << 8
		for i := 0; i < 8; i++ {
			if crc&0x8000 != 0 {
				crc = (crc << 1) ^ 0x1021
			} else {
				crc <<= 1
			}
		}
	}
	return crc
}

func CalcChecksum(data []byte) uint16 {
	return crc16Update(0xFFFF, data)
}

func WritePacket(w io.Writer, op uint8, payload []byte) error {
	if len(payload) > 0xFFFF {
		return errors.New("payload too large")
	}

	var prefix [headerPrefixLen]byte
	binary.BigEndian.PutUint16(prefix[0:2], Magic)
	prefix[2] = Version
	prefix[3] = op
	binary.BigEndian.PutUint16(prefix[4:6], uint16(len(payload)))

	crc := crc16Update(0xFFFF, prefix[:])
	crc = crc16Update(crc, payload)

	hdr := Header{
		Magic:    Magic,
		Version:  Version,
		OpCode:   op,
		Length:   uint16(len(payload)),
		Checksum: crc,
	}
	if err := binary.Write(w, binary.BigEndian, hdr); err != nil {
		return err
	}
	if len(payload) > 0 {
		if _, err := w.Write(payload); err != nil {
			return err
		}
	}
	return nil
}

func ReadPacket(r io.Reader) (uint8, []byte, error) {
	var hdr Header
	if err := binary.Read(r, binary.BigEndian, &hdr); err != nil {
		return 0, nil, err
	}

	if hdr.Magic != Magic || hdr.Version != Version {
		return 0, nil, errors.New("invalid magic or protocol version")
	}

	payload := make([]byte, hdr.Length)
	if hdr.Length > 0 {
		if _, err := io.ReadFull(r, payload); err != nil {
			return 0, nil, err
		}
	}

	var prefix [headerPrefixLen]byte
	binary.BigEndian.PutUint16(prefix[0:2], hdr.Magic)
	prefix[2] = hdr.Version
	prefix[3] = hdr.OpCode
	binary.BigEndian.PutUint16(prefix[4:6], hdr.Length)

	crc := crc16Update(0xFFFF, prefix[:])
	crc = crc16Update(crc, payload)

	if crc != hdr.Checksum {
		return 0, nil, errors.New("checksum mismatch")
	}

	return hdr.OpCode, payload, nil
}
