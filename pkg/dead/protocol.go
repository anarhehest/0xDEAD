package dead

import (
	"encoding/binary"
	"errors"
	"io"
)

const (
	DefaultPort = 0xDEAD // 57005
	Magic       = 0xDEAD
	Version     = 0x01

	OpPing    uint8 = 0x01
	OpPong    uint8 = 0x02
	OpEcho    uint8 = 0x10
	OpFortune uint8 = 0x42
	OpError   uint8 = 0xEE
	OpBye     uint8 = 0xFF
)

type Header struct {
	Magic    uint16
	Version  uint8
	OpCode   uint8
	Length   uint16
	Checksum uint16
}

func CalcChecksum(data []byte) uint16 {
	crc := uint16(0xFFFF)
	for _, b := range data {
		crc ^= uint16(b) << 8
		for i := 0; i < 8; i++ {
			if (crc & 0x8000) != 0 {
				crc = (crc << 1) ^ 0x1021
			} else {
				crc <<= 1
			}
		}
	}
	return crc
}

func WritePacket(w io.Writer, op uint8, payload []byte) error {
	hdr := Header{
		Magic:    Magic,
		Version:  Version,
		OpCode:   op,
		Length:   uint16(len(payload)),
		Checksum: CalcChecksum(payload),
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

	if CalcChecksum(payload) != hdr.Checksum {
		return 0, nil, errors.New("checksum mismatch")
	}

	return hdr.OpCode, payload, nil
}
