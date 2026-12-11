// Package transfer implements the resumable file transfer stream protocol.
package transfer

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"slices"

	"github.com/libp2p/go-libp2p/core/peer"

	"github.com/1buran/ghost-messenger/logging"
)

// Flow control is a sliding window. With RTT in seconds and link speed in
// bytes/s, the relevant values are:
//
//	in-flight = Window * ChunkSize
//	BDP = link speed * RTT
//	throughput ≈ min(link speed, in-flight / RTT)
//
// If in-flight < BDP, the window caps throughput; if in-flight >= BDP, the
// transport's congestion control is the limit and a larger window only adds
// buffering. Equivalently, the minimum window that does not cap the link is
// ceil(BDP / ChunkSize) chunks.
//
// The defaults put 8 * 1 MiB = 8 MiB = 64 Mibit in flight, enough for a
// 100 Mbit link at 100 ms RTT (BDP ~1.25 MB, about 2 chunks) and for any LAN.
// A 1 Gbit link at 100 ms RTT (BDP ~12.5 MB, about 12 chunks) needs Window 16
// or ChunkSize 4 MiB.
//
// maxFrameSize (frame.go) is only the per-frame safety bound and is not part
// of the Window * ChunkSize calculation.
const (
	// defaultChunkSize is 1 MiB of payload per frame. It sets the resume
	// granularity and, together with Window, the in-flight data.
	defaultChunkSize = 1 << 20
	// defaultWindow is 8 chunks in flight: 8 MiB / 64 Mibit with the default
	// chunk size.
	defaultWindow = 8
	// maxChunkSize is 4 MiB of payload per frame; the frame plus protobuf
	// metadata must still fit in maxFrameSize (8 MiB).
	maxChunkSize = 4 << 20
	// maxWindow is 32 chunks in flight: up to 128 MiB / 1024 Mibit at the
	// maximum chunk size.
	maxWindow = 32
)

// logger is the package logger for transfer status and recovery messages.
var logger = logging.New("transfer")

// Transfer describes one file transfer.
type Transfer struct {
	// ID is the FILE message ID.
	ID string
	// Peer is the network peer on the other side.
	Peer peer.ID
	// Peers lists every peer allowed to serve an incoming transfer. When empty,
	// Peer is the only allowed peer.
	Peers []peer.ID
	// PeerKey is the cursor key peer part; it defaults to Peer.String().
	PeerKey string
	// Path is the final file path. The receiver uses Path+".part"; the sender
	// reads from a Source instead.
	Path string
	// Size is the file size in bytes.
	Size int64
	// SHA is the SHA-256 of the whole file. It is optional: a streaming source
	// may not know it before the transfer starts.
	SHA []byte
	// ChunkSize is the sender's chunk size; it defaults to 1 MiB and is
	// capped at 4 MiB.
	ChunkSize int
	// Window is how many chunks may be in flight; it defaults to 8 and is
	// capped at 32.
	Window int
}

func (t *Transfer) configure() {
	if t.ChunkSize == 0 {
		t.ChunkSize = defaultChunkSize
	}
	if t.Window == 0 {
		t.Window = defaultWindow
	}
}

func (t Transfer) validate() (Transfer, error) {
	switch {
	case t.ID == "":
		return t, errors.New("file id is empty")
	case t.Peer == "":
		return t, errors.New("peer is empty")
	case t.Size < 0:
		return t, errors.New("file size is negative")
	case len(t.SHA) != 0 && len(t.SHA) != sha256.Size:
		return t, fmt.Errorf("file sha256 must be %d bytes", sha256.Size)
	}
	if t.ChunkSize < 0 || t.ChunkSize > maxChunkSize {
		return t, fmt.Errorf("chunk size %d is out of range", t.ChunkSize)
	}
	if t.Window < 0 || t.Window > maxWindow {
		return t, fmt.Errorf("window %d is out of range", t.Window)
	}
	return t, nil
}

// allows reports whether remote may serve this incoming transfer. A contact
// account may have several devices, so an incoming stream can come from any
// peer listed by the contact repository.
func (t Transfer) allows(remote peer.ID) bool {
	if len(t.Peers) == 0 {
		return t.Peer == remote
	}
	return slices.Contains(t.Peers, remote)
}

func (t Transfer) peerKey() string {
	if t.PeerKey != "" {
		return t.PeerKey
	}
	return t.Peer.String()
}

// offset converts a wire offset and checks it against the file size.
func (t Transfer) offset(v uint64) (int64, error) {
	if v > uint64(t.Size) { //nolint:gosec // size is non-negative
		return 0, fmt.Errorf("offset %d is out of range", v)
	}
	return int64(v), nil //nolint:gosec // v is bounded by size
}
