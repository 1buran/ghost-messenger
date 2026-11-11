package protocol

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/libp2p/go-libp2p/core/crypto"
	"github.com/libp2p/go-libp2p/core/network"
	"github.com/libp2p/go-libp2p/core/peer"
)

var (
	ErrVerificationFailed = errors.New("signature verification failed")
	ErrSenderIDMismatch   = errors.New("sender ID does not match network peer")
	ErrMessageTooLarge    = errors.New("message too large")
)

// ReadTimeout is the time a peer may stay silent in the middle of a message:
// every chunk that arrives renews the deadline, so a slow transfer runs as long
// as it makes progress, and only a stalled peer is dropped.
const ReadTimeout = 30 * time.Second

// todo: budget the whole message, not only the silence between its chunks: a
// peer that dribbles a byte every few seconds holds the stream, and the buffer,
// forever. The budget could be a constant reserve plus the claimed length
// divided by a guaranteed speed, for example length / 100 KiB/s.

// Incoming is a validated protocol message together with its raw protobuf
// payload as received on the wire. The payload can be stored without marshaling
// the decoded message again.
type Incoming struct {
	// Message is the decoded protocol message.
	Message *GhostMessage
	// Payload is the raw protobuf payload as received on the wire.
	Payload []byte
	// Peer is the network peer that sent the message.
	Peer peer.ID
}

// ReadIncoming reads and validates a message and returns its raw payload too.
func ReadIncoming(r io.Reader, peerID peer.ID, identical func(peerID peer.ID, sender string) bool) (*Incoming, error) {
	lengthBuf := make([]byte, 4)
	if _, err := io.ReadFull(r, lengthBuf); err != nil {
		return nil, err
	}
	length := binary.BigEndian.Uint32(lengthBuf)

	// The length prefix is not authenticated: the sender and the signature are
	// checked after the body is read. The buffer therefore grows with the bytes
	// the peer actually sends instead of being allocated for the claimed
	// length, otherwise four bytes of the prefix reserve 4 GiB of the address
	// space and the heap for every stream that claims them.
	var data bytes.Buffer
	if _, err := io.CopyN(&data, r, int64(length)); err != nil {
		return nil, err
	}

	// todo: chunked blob transfer with the body saved on disk: the whole message
	// is assembled in memory here and the payload is copied again by Unmarshal,
	// so big data (a 4K video) cannot go this way.
	envelope := &Envelope{}
	if err := proto.Unmarshal(data.Bytes(), envelope); err != nil {
		return nil, err
	}

	payload := envelope.GetPayload()
	msg := &GhostMessage{}
	if err := proto.Unmarshal(payload, msg); err != nil {
		return nil, err
	}

	if !identical(peerID, msg.GetSenderId()) {
		return nil, ErrSenderIDMismatch
	}

	pubKey, err := peerID.ExtractPublicKey()
	if err != nil {
		return nil, fmt.Errorf("extract public key failed: %w", err)
	}

	if valid, err := pubKey.Verify(payload, envelope.GetSign()); !valid || err != nil {
		return nil, ErrVerificationFailed
	}

	return &Incoming{Message: msg, Payload: payload, Peer: peerID}, nil
}

// Read reads and validates a message and returns its decoded form. Use
// ReadIncoming when the raw payload is needed as well.
func Read(r io.Reader, peerID peer.ID, identical func(peerID peer.ID, sender string) bool) (*GhostMessage, error) {
	in, err := ReadIncoming(r, peerID, identical)
	if err != nil {
		return nil, err
	}
	return in.Message, nil
}

// IdleReader wraps the stream so that every read carries its own deadline (see
// ReadTimeout). Pass it to Read: neither the length prefix nor the body of a
// message may hold the stream forever, while a peer that keeps sending is read
// for as long as the message needs.
func IdleReader(s network.Stream) io.Reader {
	return idleReader{stream: s}
}

type idleReader struct {
	stream network.Stream
}

func (r idleReader) Read(p []byte) (int, error) {
	if err := r.stream.SetReadDeadline(time.Now().Add(ReadTimeout)); err != nil {
		return 0, fmt.Errorf("failed to set the read deadline: %w", err)
	}
	return r.stream.Read(p)
}

// Write marshals msg, signs it and writes the length-prefixed envelope.
func Write(w io.Writer, msg *GhostMessage, priv crypto.PrivKey) (int, error) {
	payload, err := proto.Marshal(msg)
	if err != nil {
		return 0, err
	}
	return WritePayload(w, payload, priv)
}

// WritePayload signs an already marshaled payload and writes the length-prefixed
// envelope.
func WritePayload(w io.Writer, payload []byte, priv crypto.PrivKey) (int, error) {
	sign, err := priv.Sign(payload)
	if err != nil {
		return 0, err
	}

	envelope := &Envelope{
		Payload: payload,
		Sign:    sign,
	}

	// write message prefix - length of message
	data, err := proto.Marshal(envelope)
	if err != nil {
		return 0, err
	}

	if uint64(len(data)) > uint64(^uint32(0)) {
		return 0, fmt.Errorf("%w: %d bytes", ErrMessageTooLarge, len(data))
	}

	lengthBuf := make([]byte, 4)
	binary.BigEndian.PutUint32(lengthBuf, uint32(len(data))) //nolint:gosec // length is bounded by the check above

	var n int
	if n, err = w.Write(lengthBuf); err != nil {
		return n, err
	}

	// write the message
	// todo: check for short writes (nn < len(data) with err == nil) for
	// correctness with custom writers.
	nn, err := w.Write(data)
	n += nn
	return n, err
}
