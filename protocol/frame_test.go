package protocol

import (
	"bytes"
	"errors"
	"testing"
)

type shortWriter struct {
	buf bytes.Buffer
	max int
}

func (w *shortWriter) Write(p []byte) (int, error) {
	if len(p) > w.max {
		p = p[:w.max]
	}
	return w.buf.Write(p)
}

func TestWriteProtoHandlesShortWrites(t *testing.T) {
	t.Parallel()

	want := &GhostPairDevices{
		Type:   GhostPairDevices_PAIR_HELLO,
		Secret: []byte{1, 2, 3},
	}
	writer := &shortWriter{max: 1}
	if _, err := WriteProto(writer, want, 1024); err != nil {
		t.Fatal("❌", err)
	}

	got, err := ReadPairDevices(&writer.buf)
	if err != nil {
		t.Fatal("❌", err)
	}
	if got.GetType() != want.GetType() ||
		!bytes.Equal(got.GetSecret(), want.GetSecret()) {
		t.Fatalf("❌ frame = %+v, want %+v", got, want)
	}
}

func TestWriteProtoRejectsOversizedFrame(t *testing.T) {
	t.Parallel()

	var buf bytes.Buffer
	msg := &GhostPairDevices{Secret: []byte{1, 2, 3}}
	if _, err := WriteProto(&buf, msg, 1); !errors.Is(err, ErrFrameTooLarge) {
		t.Fatalf("❌ WriteProto() error = %v, want %v", err, ErrFrameTooLarge)
	}
}
