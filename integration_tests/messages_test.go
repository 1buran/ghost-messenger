//go:build integration

package integration

import (
	"sync"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/1buran/ghost-messenger/messages"
	"github.com/1buran/ghost-messenger/protocol"
	"github.com/1buran/ghost-messenger/types"
)

// messageStore is the in-memory history of one account. It implements the
// storage interface rendered by handlers.History.
type messageStore struct {
	mu     sync.Mutex
	byPeer map[types.GhostID][]messages.Message
	byID   map[string]messages.Message
}

func newMessageStore() *messageStore {
	return &messageStore{
		byPeer: make(map[types.GhostID][]messages.Message),
		byID:   make(map[string]messages.Message),
	}
}

func (s *messageStore) add(
	id string,
	peer types.GhostID,
	direction messages.Direction,
	status messages.Status,
	sender types.GhostID,
	text string,
	at time.Time,
) {
	data, _ := proto.Marshal(&protocol.GhostMessage{
		Type:      protocol.GhostMessage_TEXT,
		Id:        id,
		SenderId:  string(sender),
		Text:      text,
		Timestamp: at.Unix(),
	})
	item := messages.Message{
		Cursor:    []byte(id),
		Peer:      peer,
		Direction: direction,
		Status:    status,
		Data:      data,
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	s.byPeer[peer] = append(s.byPeer[peer], item)
	s.byID[id] = item
}

func (s *messageStore) markDelivered(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()

	item, ok := s.byID[id]
	if !ok {
		return
	}
	item.Status = messages.Delivered
	s.byID[id] = item

	for peer := range s.byPeer {
		items := s.byPeer[peer]
		for i := range items {
			if string(items[i].Cursor) == id {
				items[i].Status = messages.Delivered
			}
		}
		s.byPeer[peer] = items
	}
}

func (s *messageStore) FeedMessages([]byte, int) ([]messages.Message, error) {
	return nil, nil
}

func (s *messageStore) LoadMessages(peer types.GhostID, _ []byte, _ int) ([]messages.Message, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	return append([]messages.Message(nil), s.byPeer[peer]...), nil
}

func (s *messageStore) AroundMessages(
	peer types.GhostID,
	_ []byte,
	_, _ int,
) ([]messages.Message, error) {
	return s.LoadMessages(peer, nil, 0)
}

func (s *messageStore) SearchMessages(
	types.GhostID,
	[]byte,
	int,
	func([]byte) bool,
	func(messages.Message) bool,
) ([]messages.Message, error) {
	return nil, nil
}

func (s *messageStore) AfterMessages(
	types.GhostID,
	[]byte,
	int,
) ([]messages.Message, error) {
	return nil, nil
}

func (s *messageStore) HistoryMessage(id []byte) (messages.Message, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	item, ok := s.byID[string(id)]
	if !ok {
		return messages.Message{}, messages.ErrNotFound
	}
	return item, nil
}
