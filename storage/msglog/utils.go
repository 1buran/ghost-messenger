package msglog

import (
	"bytes"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"fmt"

	"google.golang.org/protobuf/proto"

	"github.com/dgraph-io/badger/v4"

	"github.com/1buran/ghost-messenger/domain"
	msglog "github.com/1buran/ghost-messenger/msglog"
	"github.com/1buran/ghost-messenger/protocol"
	"github.com/1buran/ghost-messenger/types"
)

const (
	eventKeyPrefix  = "msg:log:"
	eventIDPrefix   = "msg:logid:"
	streamKeyPrefix = "msg:stream:"
	numWidth        = 8

	defaultLimit = 50
	maxLimit     = 200
)

func normalizeLimit(limit int) int {
	switch {
	case limit <= 0:
		return defaultLimit
	case limit > maxLimit:
		return maxLimit
	default:
		return limit
	}
}

// eventKey is msg:log:<chat>:<account>:<device>:<gen>:<seq>.
func eventKey(chat types.GhostID, origin OriginKey, seq uint64) []byte {
	key := originEventPrefix(chat, origin)
	return append(key, encodeNum(seq)...)
}

// eventPrefix is msg:log:<chat>:.
func eventPrefix(chat types.GhostID) []byte {
	return []byte(eventKeyPrefix + string(chat) + ":")
}

// originEventPrefix is msg:log:<chat>:<account>:<device>:<gen>:.
func originEventPrefix(chat types.GhostID, origin OriginKey) []byte {
	key := eventPrefix(chat)
	key = append(key, origin.Account...)
	key = append(key, ':')
	key = append(key, origin.Device...)
	key = append(key, ':')
	key = append(key, encodeNum(origin.Gen)...)
	return append(key, ':')
}

func eventIDKey(id string) []byte { return []byte(eventIDPrefix + id) }

// headKey is msg:stream:<chat>:<account>:<device>:<gen>.
func headKey(chat types.GhostID, origin OriginKey) []byte {
	key := []byte(streamKeyPrefix + string(chat) + ":")
	key = append(key, origin.Account...)
	key = append(key, ':')
	key = append(key, origin.Device...)
	key = append(key, ':')
	return append(key, encodeNum(origin.Gen)...)
}

func headPrefix(chat types.GhostID) []byte {
	return []byte(streamKeyPrefix + string(chat) + ":")
}

func encodeNum(value uint64) []byte {
	encoded := make([]byte, numWidth)
	binary.BigEndian.PutUint64(encoded, value)
	return encoded
}

func decodeNum(value []byte) (uint64, error) {
	if len(value) != numWidth {
		return 0, errors.New("msglog number is malformed")
	}
	return binary.BigEndian.Uint64(value), nil
}

// originHead is the highest origin sequence stored for one origin stream.
type originHead struct {
	origin OriginKey
	last   uint64
}

// validateEvent validates an event and returns its decoded payload.
func validateEvent(event *protocol.GhostMessagesLog) (*protocol.GhostMessage, error) {
	if event == nil {
		return nil, errors.New("msglog entry is nil")
	}
	if event.GetChatId() == "" {
		return nil, errors.New("msglog chat id is empty")
	}
	if event.GetDeviceId() == "" {
		return nil, errors.New("msglog device id is empty")
	}
	if len(event.GetPayload()) == 0 {
		return nil, errors.New("msglog payload is empty")
	}
	if len(event.GetSign()) == 0 {
		return nil, errors.New("msglog sign is empty")
	}

	message := new(protocol.GhostMessage)
	if err := proto.Unmarshal(event.GetPayload(), message); err != nil {
		return nil, fmt.Errorf("failed to unmarshal msglog payload: %w", err)
	}
	if !domain.IsUUID(message.GetId()) || message.GetSenderId() == "" {
		return nil, errors.New("msglog payload is not a chat message")
	}
	if message.GetOriginGen() == 0 {
		return nil, errors.New("msglog origin generation is zero")
	}
	if message.GetOriginSeq() == 0 {
		return nil, errors.New("msglog origin sequence is zero")
	}
	return message, nil
}

func originFromEvent(event *protocol.GhostMessagesLog, message *protocol.GhostMessage) OriginKey {
	return OriginKey{
		Account: types.GhostID(message.GetSenderId()),
		Device:  types.PeerID(event.GetDeviceId()),
		Gen:     message.GetOriginGen(),
	}
}

// logEntry is an indexed event and its log key.
type logEntry struct {
	key   []byte
	event *protocol.GhostMessagesLog
}

// findEvent returns the stored event for messageID. It returns
// msglog.ErrEventNotFound when the event is absent.
func findEvent(txn *badger.Txn, chat types.GhostID, messageID string) (logEntry, error) {
	item, err := txn.Get(eventIDKey(messageID))
	if errors.Is(err, badger.ErrKeyNotFound) {
		return logEntry{}, msglog.ErrEventNotFound
	}
	if err != nil {
		return logEntry{}, err
	}
	key, err := item.ValueCopy(nil)
	if err != nil {
		return logEntry{}, err
	}

	item, err = txn.Get(key)
	if errors.Is(err, badger.ErrKeyNotFound) {
		return logEntry{}, msglog.ErrEventNotFound
	}
	if err != nil {
		return logEntry{}, err
	}
	data, err := item.ValueCopy(nil)
	if err != nil {
		return logEntry{}, err
	}
	event := new(protocol.GhostMessagesLog)
	if err := proto.Unmarshal(data, event); err != nil {
		return logEntry{}, err
	}
	if event.GetChatId() != string(chat) {
		return logEntry{}, msglog.ErrEventNotFound
	}
	return logEntry{key: key, event: event}, nil
}

// head returns the highest stored origin sequence.
func head(txn *badger.Txn, chat types.GhostID, origin OriginKey) (uint64, error) {
	item, err := txn.Get(headKey(chat, origin))
	if errors.Is(err, badger.ErrKeyNotFound) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	value, err := item.ValueCopy(nil)
	if err != nil {
		return 0, err
	}
	return decodeNum(value)
}

// setHead stores seq when it is greater than the current head.
func setHead(txn *badger.Txn, chat types.GhostID, origin OriginKey, seq uint64) error {
	head, err := head(txn, chat, origin)
	if err != nil {
		return err
	}
	if seq <= head {
		return nil
	}
	return txn.Set(headKey(chat, origin), encodeNum(seq))
}

func heads(txn *badger.Txn, chat types.GhostID) ([]originHead, error) {
	prefix := headPrefix(chat)
	heads := make([]originHead, 0)
	it := txn.NewIterator(badger.DefaultIteratorOptions)
	defer it.Close()

	for it.Seek(prefix); it.ValidForPrefix(prefix); it.Next() {
		origin, err := parseHeadKey(it.Item().Key(), prefix)
		if err != nil {
			return nil, err
		}
		value, err := it.Item().ValueCopy(nil)
		if err != nil {
			return nil, err
		}
		last, err := decodeNum(value)
		if err != nil {
			return nil, err
		}
		if last == 0 {
			continue
		}
		heads = append(heads, originHead{origin: origin, last: last})
	}
	return heads, nil
}

func parseHeadKey(key, prefix []byte) (OriginKey, error) {
	rest := key[len(prefix):]
	parts := bytes.SplitN(rest, []byte(":"), 3)
	if len(parts) != 3 {
		return OriginKey{}, errors.New("msglog stream key is malformed")
	}
	gen, err := decodeNum(parts[2])
	if err != nil {
		return OriginKey{}, err
	}
	return OriginKey{
		Account: types.GhostID(parts[0]),
		Device:  types.PeerID(parts[1]),
		Gen:     gen,
	}, nil
}

// cloneEvent decouples the queued event from the caller's message.
func cloneEvent(event *protocol.GhostMessagesLog) *protocol.GhostMessagesLog {
	return proto.Clone(event).(*protocol.GhostMessagesLog)
}

func loadSeen(txn *badger.Txn, chat types.GhostID, origin OriginKey) (uint64, error) {
	item, err := txn.Get(seenKey(chat, origin))
	if errors.Is(err, badger.ErrKeyNotFound) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	value, err := item.ValueCopy(nil)
	if err != nil {
		return 0, err
	}
	return decodeNum(value)
}

func validateOrigin(chat types.GhostID, origin OriginKey) error {
	switch {
	case chat == "":
		return errors.New("chat is empty")
	case origin.Account == "":
		return errors.New("origin account is empty")
	case origin.Device == "":
		return errors.New("origin device is empty")
	case origin.Gen == 0:
		return errors.New("origin generation is zero")
	default:
		return nil
	}
}

func seenPrefix(chat types.GhostID) []byte {
	return []byte(seenKeyPrefix + string(chat) + ":")
}

func seenKey(chat types.GhostID, origin OriginKey) []byte {
	key := seenPrefix(chat)
	key = appendOrigin(key, origin)
	key = append(key, ':')
	return append(key, encodeNum(origin.Gen)...)
}

func parseSeenKey(key, prefix []byte) (OriginKey, error) {
	rest := key[len(prefix):]
	parts := bytes.SplitN(rest, []byte(":"), 3)
	if len(parts) != 3 {
		return OriginKey{}, errors.New("seen key is malformed")
	}
	gen, err := decodeNum(parts[2])
	if err != nil {
		return OriginKey{}, err
	}
	return OriginKey{
		Account: types.GhostID(parts[0]),
		Device:  types.PeerID(parts[1]),
		Gen:     gen,
	}, nil
}

func appendOrigin(key []byte, origin OriginKey) []byte {
	key = append(key, origin.Account...)
	key = append(key, ':')
	return append(key, origin.Device...)
}

func newOriginGen() (uint64, error) {
	var value [originGenWidth]byte
	for {
		if _, err := rand.Read(value[:]); err != nil {
			return 0, fmt.Errorf("failed to generate origin generation: %w", err)
		}
		gen := binary.BigEndian.Uint64(value[:])
		if gen != 0 {
			return gen, nil
		}
	}
}

func encodeOriginGen(gen uint64) []byte {
	value := make([]byte, originGenWidth)
	binary.BigEndian.PutUint64(value, gen)
	return value
}

func decodeOriginGen(value []byte) (uint64, error) {
	if len(value) != originGenWidth {
		return 0, errors.New("origin generation is malformed")
	}
	gen := binary.BigEndian.Uint64(value)
	if gen == 0 {
		return 0, errors.New("origin generation is zero")
	}
	return gen, nil
}
