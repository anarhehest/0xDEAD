package dead

import "fmt"

type ErrorCode uint8

const (
	ErrUnknownOpcode ErrorCode = 0x01
	ErrBadLength     ErrorCode = 0x02
	ErrRateLimited   ErrorCode = 0x03
	ErrBadPayload    ErrorCode = 0x04
	ErrInternal      ErrorCode = 0x05
)

func (c ErrorCode) String() string {
	switch c {
	case ErrUnknownOpcode:
		return "UNKNOWN_OPCODE"
	case ErrBadLength:
		return "BAD_LENGTH"
	case ErrRateLimited:
		return "RATE_LIMITED"
	case ErrBadPayload:
		return "BAD_PAYLOAD"
	case ErrInternal:
		return "INTERNAL"
	default:
		return fmt.Sprintf("ERROR_0x%02X", uint8(c))
	}
}
func EncodeError(code ErrorCode, text string) []byte {
	out := make([]byte, 1+len(text))
	out[0] = byte(code)
	copy(out[1:], text)
	return out
}
func DecodeError(data []byte) (ErrorCode, string, error) {
	if len(data) == 0 {
		return 0, "", fmt.Errorf("empty OpError payload")
	}
	return ErrorCode(data[0]), string(data[1:]), nil
}
