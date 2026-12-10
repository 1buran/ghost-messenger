package messages

import (
	"testing"

	"github.com/1buran/ghost-messenger/protocol"
	"github.com/1buran/ghost-messenger/types"
)

type fakeReactionStore struct {
	msgID   string
	from    types.GhostID
	code    string
	err     error
	called  bool
	deleted bool
}

func (f *fakeReactionStore) SaveReactionEvent(msgID string, from types.GhostID, code string, _ string) error {
	f.called, f.deleted = true, false
	f.msgID, f.from, f.code = msgID, from, code
	return f.err
}

func (f *fakeReactionStore) DeleteReactionEvent(msgID string, from types.GhostID, _ string) error {
	f.called, f.deleted = true, true
	f.msgID, f.from, f.code = msgID, from, ""
	return f.err
}

func TestReactionModelSavesValidReaction(t *testing.T) {
	t.Parallel()

	store := &fakeReactionStore{}
	model, err := NewReactionModel(store)
	if err != nil {
		t.Fatal("❌", err)
	}

	msgID := "123e4567-e89b-12d3-a456-426614174001"
	msg := protocol.NewTextMessage("peer-1", protocol.GhostMessage_REACTION, msgID)
	msg.Blob = []byte("heart")

	eff := model.Update(incoming(msg))
	if eff == nil {
		t.Fatal("❌ expected an effect")
	}
	drain(t, model, eff)

	if !store.called || store.msgID != msgID || store.from != "peer-1" || store.code != "heart" {
		t.Fatalf("❌ SaveReaction(%q, %q, %q), want (%q, peer-1, heart)",
			store.msgID, store.from, store.code, msgID)
	}
}

func TestReactionModelDeletesReaction(t *testing.T) {
	t.Parallel()

	store := &fakeReactionStore{}
	model, err := NewReactionModel(store)
	if err != nil {
		t.Fatal("❌", err)
	}

	msgID := "123e4567-e89b-12d3-a456-426614174001"
	msg := protocol.NewTextMessage("peer-1", protocol.GhostMessage_REACTION_DELETE, msgID)

	eff := model.Update(incoming(msg))
	if eff == nil {
		t.Fatal("❌ expected an effect")
	}
	drain(t, model, eff)

	if !store.called || !store.deleted || store.msgID != msgID || store.from != "peer-1" {
		t.Fatalf("❌ DeleteReaction(%q, %q), want (%q, peer-1)",
			store.msgID, store.from, msgID)
	}
}

func TestReactionModelIgnoresInvalidReaction(t *testing.T) {
	t.Parallel()

	msgID := "123e4567-e89b-12d3-a456-426614174001"
	tests := map[string]*protocol.GhostMessage{
		"wrong type": {
			Type:     protocol.GhostMessage_TEXT,
			Id:       testUUID,
			Text:     "heart",
			SenderId: "peer-1",
		},
		"bad message ID": {
			Type:     protocol.GhostMessage_REACTION,
			Id:       testUUID,
			Text:     "bad",
			Blob:     []byte("heart"),
			SenderId: "peer-1",
		},
		"bad code": {
			Type:     protocol.GhostMessage_REACTION,
			Id:       testUUID,
			Text:     msgID,
			Blob:     []byte("❤️"),
			SenderId: "peer-1",
		},
		"empty sender": {
			Type: protocol.GhostMessage_REACTION,
			Id:   testUUID,
			Text: msgID,
			Blob: []byte("heart"),
		},
	}

	for name, msg := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			store := &fakeReactionStore{}
			model, err := NewReactionModel(store)
			if err != nil {
				t.Fatal("❌", err)
			}

			if eff := model.Update(incoming(msg)); eff != nil {
				t.Fatal("❌ expected no effect for an invalid reaction")
			}
			if store.called {
				t.Fatalf("❌ SaveReaction was called with %q", store.msgID)
			}
		})
	}
}

func TestNewReactionModelRejectsNil(t *testing.T) {
	t.Parallel()

	if _, err := NewReactionModel(nil); err == nil {
		t.Fatal("❌ NewReactionModel(nil) succeeded, want error")
	}
}
