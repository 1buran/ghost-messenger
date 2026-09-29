package protocol

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"

	"google.golang.org/protobuf/proto"

	"github.com/libp2p/go-libp2p/core/crypto"
	"github.com/libp2p/go-libp2p/core/peer"
)

var (
	ErrVerificationFailed = errors.New("signature verification failed")
	ErrSenderIDMismatch   = errors.New("sender ID does not match network peer")
)

func Read(r io.Reader, peerID peer.ID, identical func(peerID peer.ID, sender string) bool) (*GhostMessage, error) {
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

	msg := &GhostMessage{}
	if err := proto.Unmarshal(envelope.GetPayload(), msg); err != nil {
		return nil, err
	}

	if !identical(peerID, msg.GetSenderId()) {
		return nil, ErrSenderIDMismatch
	}

	pubKey, err := peerID.ExtractPublicKey()
	if err != nil {
		return nil, fmt.Errorf("extract public key failed: %w", err)
	}

	if valid, err := pubKey.Verify(envelope.GetPayload(), envelope.GetSign()); !valid || err != nil {
		return nil, ErrVerificationFailed
	}

	return msg, nil
}

func Write(w io.Writer, msg *GhostMessage, priv crypto.PrivKey) (int, error) {
	payload, err := proto.Marshal(msg)
	if err != nil {
		return 0, err
	}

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
		return 0, fmt.Errorf("message too large: %d bytes", len(data))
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
