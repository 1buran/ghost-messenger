package protocol

import (
	"bytes"
	"errors"
	"testing"
)

func TestPairingFramesRoundTrip(t *testing.T) {
	t.Parallel()

	hello := &GhostPairDevices{
		Type:       GhostPairDevices_PAIR_HELLO,
		Secret:     []byte{1, 2, 3},
		AccountId:  "AbCdEf12345",
		AccountPub: []byte{4, 5, 6},
	}
	var buf bytes.Buffer
	if _, err := WritePairDevices(&buf, hello); err != nil {
		t.Fatal("❌", err)
	}
	gotHello, err := ReadPairDevices(&buf)
	if err != nil {
		t.Fatal("❌", err)
	}
	if gotHello.GetType() != hello.GetType() ||
		!bytes.Equal(gotHello.GetSecret(), hello.GetSecret()) ||
		gotHello.GetAccountId() != hello.GetAccountId() ||
		!bytes.Equal(gotHello.GetAccountPub(), hello.GetAccountPub()) {
		t.Fatalf("❌ pairing hello = %+v, want %+v", gotHello, hello)
	}

	accept := &GhostPairDevices{
		Type: GhostPairDevices_PAIR_ACCEPT,
		Cert: &GhostDeviceCert{},
	}
	buf.Reset()
	if _, err := WritePairDevices(&buf, accept); err != nil {
		t.Fatal("❌", err)
	}
	gotAccept, err := ReadPairDevices(&buf)
	if err != nil {
		t.Fatal("❌", err)
	}
	if gotAccept.GetType() != accept.GetType() || gotAccept.GetCert() == nil {
		t.Fatalf("❌ pairing accept = %+v, want %+v", gotAccept, accept)
	}
}

func TestReadPairDevicesRejectsOversizedFrame(t *testing.T) {
	t.Parallel()

	var buf bytes.Buffer
	buf.Write([]byte{0, 1, 0, 1}) // 65537 bytes, one above the limit.
	if _, err := ReadPairDevices(&buf); !errors.Is(err, ErrFrameTooLarge) {
		t.Fatalf("❌ ReadPairDevices() error = %v, want %v", err, ErrFrameTooLarge)
	}
}
