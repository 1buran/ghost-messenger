package protocol

import (
	"bytes"
	"errors"
	"testing"
)

func TestDeviceControlRoundTrip(t *testing.T) {
	t.Parallel()

	want := &GhostDeviceControl{
		Type:      GhostDeviceControl_CERT_REQUIRED,
		AccountId: "account-1",
	}

	var buf bytes.Buffer
	if _, err := WriteDeviceControl(&buf, want); err != nil {
		t.Fatal("❌", err)
	}

	got, err := ReadDeviceControl(&buf)
	if err != nil {
		t.Fatal("❌", err)
	}
	if got.GetType() != want.GetType() ||
		got.GetAccountId() != want.GetAccountId() {
		t.Fatalf("❌ ReadDeviceControl() = %+v, want %+v", got, want)
	}
}

func TestReadDeviceControlRejectsOversizedFrame(t *testing.T) {
	t.Parallel()

	var buf bytes.Buffer
	buf.Write([]byte{0, 1, 0, 1}) // 65537 bytes, one above the limit.
	if _, err := ReadDeviceControl(&buf); !errors.Is(err, ErrDeviceControlTooLarge) {
		t.Fatalf("❌ ReadDeviceControl() error = %v, want %v", err, ErrDeviceControlTooLarge)
	}
}
