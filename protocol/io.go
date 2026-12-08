package protocol

import (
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

// MaxMessageSize bounds one GhostMessage frame. File bodies travel over the
// separate file stream and are not bounded by this value.
const MaxMessageSize = 8 << 20

var (
	ErrVerificationFailed = errors.New("signature verification failed")
	ErrSenderIDMismatch   = errors.New("sender ID does not match network peer")
	// ErrFrameTooLarge reports a frame above the caller's size limit.
	ErrFrameTooLarge = errors.New("frame too large")
)

// ReadProto reads one length-prefixed protobuf frame into msg. The frame body
// is allocated exactly after the declared length passes the max check.
func ReadProto(r io.Reader, msg proto.Message, max uint32) error {
	if msg == nil {
		return errors.New("frame message is nil")
	}

	data, err := readFrame(r, max)
	if err != nil {
		return err
	}
	if err := proto.Unmarshal(data, msg); err != nil {
		return fmt.Errorf("failed to unmarshal frame: %w", err)
	}
	return nil
}

// WriteProto marshals msg and writes one length-prefixed protobuf frame.
func WriteProto(w io.Writer, msg proto.Message, max uint32) (int, error) {
	if msg == nil {
		return 0, errors.New("frame message is nil")
	}

	data, err := proto.Marshal(msg)
	if err != nil {
		return 0, fmt.Errorf("failed to marshal frame: %w", err)
	}
	return writeFrame(w, data, max)
}

func readFrame(r io.Reader, max uint32) ([]byte, error) {
	var lengthBuf [4]byte
	if _, err := io.ReadFull(r, lengthBuf[:]); err != nil {
		return nil, err
	}

	length := binary.BigEndian.Uint32(lengthBuf[:])
	if length > max {
		return nil, fmt.Errorf("%w: %d bytes", ErrFrameTooLarge, length)
	}

	data := make([]byte, length)
	if _, err := io.ReadFull(r, data); err != nil {
		return nil, err
	}
	return data, nil
}

func writeFrame(w io.Writer, data []byte, max uint32) (int, error) {
	if uint64(len(data)) > uint64(max) {
		return 0, fmt.Errorf("%w: %d bytes", ErrFrameTooLarge, len(data))
	}

	var lengthBuf [4]byte
	binary.BigEndian.PutUint32(lengthBuf[:], uint32(len(data))) //nolint:gosec // length is bounded by the check above

	n, err := writeAll(w, lengthBuf[:])
	if err != nil {
		return n, err
	}
	nn, err := writeAll(w, data)
	return n + nn, err
}

func writeAll(w io.Writer, p []byte) (int, error) {
	total := 0
	for len(p) > 0 {
		n, err := w.Write(p)
		total += n
		if err != nil {
			return total, err
		}
		if n == 0 {
			return total, io.ErrShortWrite
		}
		p = p[n:]
	}
	return total, nil
}

// ReadTimeout is the time a peer may stay silent in the middle of a message:
// every chunk that arrives renews the deadline, so a slow transfer runs as long
// as it makes progress, and only a stalled peer is dropped.
const ReadTimeout = 30 * time.Second

// todo: budget the whole message, not only the silence between its chunks: a
// peer that dribbles a byte every few seconds holds the stream and its bounded
// buffer for a long time. The budget could be a constant reserve plus the
// claimed length divided by a guaranteed speed, for example length / 100 KiB/s.

// Incoming is a protocol message with its raw protobuf payload as received on
// the wire. ReadEnvelope populates Message, Payload, Peer and Sign without
// verifying anything; use VerifyTransport for the transport signature,
// VerifyV1 for legacy messages, or identity.VerifyEntry for a device entry
// obtained from the device control stream.
type Incoming struct {
	// Message is the decoded protocol message.
	Message *GhostMessage
	// Payload is the raw protobuf payload as received on the wire.
	Payload []byte
	// Peer is the network peer that sent the message.
	Peer peer.ID
	// Sign is the raw envelope signature over Payload.
	Sign []byte
}

// ReadEnvelope reads an envelope and its message without verifying the
// signature. Use VerifyTransport for the transport signature, VerifyV1 for
// legacy messages, or identity.VerifyEntry with a device entry obtained from the
// device control stream.
func ReadEnvelope(r io.Reader, peerID peer.ID) (*Incoming, error) {
	// todo: chunked blob transfer with the body saved on disk: the whole message
	// is assembled in memory here and the payload is copied again by Unmarshal,
	// so big data (a 4K video) cannot go this way.
	envelope := &Envelope{}
	if err := ReadProto(r, envelope, MaxMessageSize); err != nil {
		return nil, err
	}

	payload := envelope.GetPayload()
	msg := &GhostMessage{}
	if err := proto.Unmarshal(payload, msg); err != nil {
		return nil, err
	}

	return &Incoming{
		Message: msg,
		Payload: payload,
		Peer:    peerID,
		Sign:    envelope.GetSign(),
	}, nil
}

// VerifyTransport checks that the envelope signature belongs to the transport
// peer. It does not bind the peer to the account in sender_id; use VerifyV1 or
// identity.VerifyEntry for that.
func VerifyTransport(in *Incoming) error {
	if in == nil || in.Message == nil {
		return errors.New("incoming message is nil")
	}

	pubKey, err := in.Peer.ExtractPublicKey()
	if err != nil {
		return fmt.Errorf("extract public key failed: %w", err)
	}
	if valid, err := pubKey.Verify(in.Payload, in.Sign); !valid || err != nil {
		return ErrVerificationFailed
	}
	return nil
}

// VerifyV1 validates a legacy envelope: the sender ID must match the
// authenticated transport peer and the payload signature must verify with the
// transport key.
func VerifyV1(in *Incoming, identical func(peerID peer.ID, sender string) bool) error {
	if in == nil || in.Message == nil {
		return errors.New("incoming message is nil")
	}
	if !identical(in.Peer, in.Message.GetSenderId()) {
		return ErrSenderIDMismatch
	}
	return VerifyTransport(in)
}

// ReadIncoming reads and validates a legacy v1 message and returns its raw
// payload too. Use ReadEnvelope with identity.VerifyEntry for v2 messages.
func ReadIncoming(r io.Reader, peerID peer.ID, identical func(peerID peer.ID, sender string) bool) (*Incoming, error) {
	in, err := ReadEnvelope(r, peerID)
	if err != nil {
		return nil, err
	}
	if err := VerifyV1(in, identical); err != nil {
		return nil, err
	}
	return in, nil
}

// Read reads and validates a legacy v1 message and returns its decoded form.
// Use ReadIncoming when the raw payload is needed.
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
	if priv == nil {
		return 0, errors.New("private key is nil")
	}
	sign, err := priv.Sign(payload)
	if err != nil {
		return 0, err
	}
	return WriteSignedPayload(w, payload, sign)
}

// WriteSignedPayload writes a length-prefixed envelope carrying an existing
// signature over payload.
func WriteSignedPayload(w io.Writer, payload, sign []byte) (int, error) {
	if len(sign) == 0 {
		return 0, errors.New("envelope sign is empty")
	}
	envelope := &Envelope{
		Payload: payload,
		Sign:    sign,
	}

	data, err := proto.Marshal(envelope)
	if err != nil {
		return 0, err
	}
	return writeFrame(w, data, MaxMessageSize)
}
