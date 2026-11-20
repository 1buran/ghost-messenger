package transfer

import (
	"bytes"
	"errors"
	"io"
	"testing"
)

func TestStreamSource(t *testing.T) {
	t.Parallel()

	src := NewStreamSource(bytes.NewReader([]byte("cdef")), 2)
	buf := make([]byte, 2)

	n, err := src.ReadAt(buf, 2)
	if err != nil {
		t.Fatalf("❌ first read: %v", err)
	}
	if n != 2 || string(buf) != "cd" {
		t.Fatalf("❌ first read = (%d, %q), want (2, cd)", n, buf)
	}

	if _, err := src.ReadAt(buf, 2); err == nil {
		t.Fatal("❌ repeated offset was accepted")
	}

	n, err = src.ReadAt(buf, 4)
	if err != nil {
		t.Fatalf("❌ second read: %v", err)
	}
	if n != 2 || string(buf) != "ef" {
		t.Fatalf("❌ second read = (%d, %q), want (2, ef)", n, buf)
	}

	if err := src.Close(); err != nil {
		t.Fatalf("❌ close: %v", err)
	}
}

func TestStreamSourceShort(t *testing.T) {
	t.Parallel()

	src := NewStreamSource(bytes.NewReader([]byte("ab")), 0)
	buf := make([]byte, 4)

	n, err := src.ReadAt(buf, 0)
	if !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatalf("❌ short read = %v, want io.ErrUnexpectedEOF", err)
	}
	if n != 2 {
		t.Fatalf("❌ short read count = %d, want 2", n)
	}
}

func TestKeyWithoutSHA(t *testing.T) {
	t.Parallel()

	if got := Key("peer-1", "file-1", nil); got != "transfer:peer-1:file-1" {
		t.Fatalf("❌ key = %q, want transfer:peer-1:file-1", got)
	}
}
