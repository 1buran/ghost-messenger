package chat

import (
	"errors"
	"fmt"

	"google.golang.org/protobuf/proto"

	"github.com/1buran/ghost-messenger/domain"
	"github.com/1buran/ghost-messenger/messages"
	"github.com/1buran/ghost-messenger/msglog"
	"github.com/1buran/ghost-messenger/protocol"
	"github.com/1buran/ghost-messenger/types"
)

// ErrForeignLogEvent reports a queued message whose msglog event was signed by
// another device of the same account.
var ErrForeignLogEvent = errors.New("msglog event belongs to another device")

// CreateLog creates outgoing events and reuses them on retry.
type CreateLog func(
	chat types.GhostID,
	device types.PeerID,
	account types.GhostID,
	messageID string,
	build msglog.Builder,
) (*protocol.GhostMessagesLog, error)

// createEvent returns the stored outgoing event, creating and signing it on
// first delivery. Retries reuse the same origin sequence and signature.
func (s Service) createEvent(item messages.QueuedMessage, data []byte) (*protocol.GhostMessagesLog, error) {
	chat := domain.DirectChatID(s.fromID, item.Peer)
	if chat == "" {
		return nil, errors.New("chat is empty")
	}

	message := new(protocol.GhostMessage)
	if err := proto.Unmarshal(data, message); err != nil {
		return nil, fmt.Errorf("failed to unmarshal queued message: %w", err)
	}
	if !msglog.IsLoggable(message.GetType()) || s.create == nil {
		return s.signEvent(chat, data)
	}

	event, err := s.create(
		chat,
		s.deviceID,
		s.fromID,
		string(item.ID),
		s.logBuilder(chat, message),
	)
	if err != nil {
		logger.Warn("failed to create outgoing msglog entry", "to", s.repo.Alias(item.Peer), "error", err)
		return nil, fmt.Errorf("failed to create outgoing msglog entry: %w", err)
	}
	if event.GetDeviceId() != string(s.deviceID) {
		return nil, ErrForeignLogEvent
	}
	return event, nil
}

// logBuilder returns a builder for one outgoing msglog event.
func (s Service) logBuilder(chat types.GhostID, message *protocol.GhostMessage) msglog.Builder {
	return func(gen, seq uint64) (*protocol.GhostMessagesLog, error) {
		return s.buildLogEvent(chat, message, gen, seq)
	}
}

// buildLogEvent sets origin coordinates, marshals and signs the event.
func (s Service) buildLogEvent(
	chat types.GhostID,
	message *protocol.GhostMessage,
	gen, seq uint64,
) (*protocol.GhostMessagesLog, error) {
	message.OriginGen = gen
	message.OriginSeq = seq
	payload, err := proto.Marshal(message)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal created message: %w", err)
	}
	sign, err := s.channel.Sign(payload)
	if err != nil {
		return nil, fmt.Errorf("failed to sign created message: %w", err)
	}
	return &protocol.GhostMessagesLog{
		ChatId:   string(chat),
		DeviceId: string(s.deviceID),
		Payload:  payload,
		Sign:     sign,
	}, nil
}

// signEvent is the fallback for services without a msglog.
func (s Service) signEvent(chat types.GhostID, data []byte) (*protocol.GhostMessagesLog, error) {
	sign, err := s.channel.Sign(data)
	if err != nil {
		return nil, fmt.Errorf("failed to sign outgoing message: %w", err)
	}
	return &protocol.GhostMessagesLog{
		ChatId:   string(chat),
		DeviceId: string(s.deviceID),
		Payload:  data,
		Sign:     sign,
	}, nil
}
