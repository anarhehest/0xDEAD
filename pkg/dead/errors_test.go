package dead

import "testing"

func TestEncodeDecodeError(t *testing.T) {
	tests := []struct {
		name string
		code ErrorCode
		text string
	}{
		{"unknown opcode", ErrUnknownOpcode, "UNKNOWN_OPCODE"},
		{"bad payload", ErrBadPayload, "payload must be 4 bytes"},
		{"empty text", ErrInternal, ""},
		{"non-ASCII text", ErrBadPayload, "ошибка: поле Length"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			body := EncodeError(tc.code, tc.text)
			if len(body) != 1+len(tc.text) {
				t.Fatalf("body length = %d, want %d", len(body), 1+len(tc.text))
			}
			gotCode, gotText, err := DecodeError(body)
			if err != nil {
				t.Fatalf("DecodeError: %v", err)
			}
			if gotCode != tc.code {
				t.Errorf("code = 0x%02X, want 0x%02X", gotCode, tc.code)
			}
			if gotText != tc.text {
				t.Errorf("text = %q, want %q", gotText, tc.text)
			}
		})
	}
}

func TestDecodeError_Empty(t *testing.T) {
	if _, _, err := DecodeError(nil); err == nil {
		t.Fatal("expected error for empty payload, got nil")
	}
	if _, _, err := DecodeError([]byte{}); err == nil {
		t.Fatal("expected error for empty payload, got nil")
	}
}

func TestErrorCodeString(t *testing.T) {
	if got := ErrUnknownOpcode.String(); got != "UNKNOWN_OPCODE" {
		t.Errorf("String() = %q, want UNKNOWN_OPCODE", got)
	}
	if got := ErrorCode(0x42).String(); got != "ERROR_0x42" {
		t.Errorf("String() for unknown = %q, want ERROR_0x42", got)
	}
}
