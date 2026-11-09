package messages

import (
	"bytes"
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/1buran/ghost-messenger/protocol"
)

func newTestSaveModel(t *testing.T) (*SaveModel, *fakeStore) {
	t.Helper()

	rec := &fakeStore{}
	model, err := NewSaveModel(rec)
	if err != nil {
		t.Fatal("❌", err)
	}
	return model, rec
}

func TestSaveModelRecordsRenderableMessages(t *testing.T) {
	t.Parallel()

	for _, typ := range []protocol.GhostMessage_Type{
		protocol.GhostMessage_TEXT,
		protocol.GhostMessage_HTML,
		protocol.GhostMessage_IMAGE,
	} {
		t.Run(typ.String(), func(t *testing.T) {
			t.Parallel()

			model, rec := newTestSaveModel(t)
			msg := protocol.NewTextMessage("peer-1", typ, "hello")
			if typ == protocol.GhostMessage_IMAGE {
				msg = protocol.NewBlobMessage("peer-1", typ, []byte{1, 2, 3}, "hello")
			}

			eff := model.Update(&protocol.Incoming{Message: msg})
			if eff == nil {
				t.Fatal("❌ expected an effect")
			}
			drain(t, model, eff)

			if len(rec.records) != 1 {
				t.Fatalf("❌ records = %d, want 1", len(rec.records))
			}
			got := rec.records[0]
			if got.peer != "peer-1" || got.status != Received || got.direction != Incoming || got.msg.GetId() != msg.GetId() {
				t.Fatalf("❌ record = %+v, want peer-1, Received, Incoming and the same ID", got)
			}
		})
	}
}

func TestSaveModelIgnoresReaction(t *testing.T) {
	t.Parallel()

	model, rec := newTestSaveModel(t)
	msg := protocol.NewTextMessage("peer-1", protocol.GhostMessage_REACTION, testUUID)
	msg.Blob = []byte("heart")

	if eff := model.Update(&protocol.Incoming{Message: msg}); eff != nil {
		t.Fatal("❌ expected no effect: reactions are persisted by ReactionModel")
	}
	if len(rec.records) != 0 {
		t.Fatalf("❌ records = %d, want none", len(rec.records))
	}
}

func TestSaveModelUsesIncomingPayload(t *testing.T) {
	t.Parallel()

	model, rec := newTestSaveModel(t)
	msg := protocol.NewTextMessage("peer-1", protocol.GhostMessage_TEXT, "hello")
	payload, err := proto.Marshal(msg)
	if err != nil {
		t.Fatal("❌", err)
	}
	payload = append(payload, 0x78, 0x01) // an unknown field distinguishes the raw payload

	eff := model.Update(&protocol.Incoming{Message: msg, Payload: payload})
	if eff == nil {
		t.Fatal("❌ expected an effect")
	}
	drain(t, model, eff)

	if len(rec.records) != 1 || !bytes.Equal(rec.records[0].data, payload) {
		t.Fatal("❌ the incoming payload was not stored as is")
	}
}

func TestSaveModelIgnoresDuplicate(t *testing.T) {
	t.Parallel()

	model, rec := newTestSaveModel(t)
	rec.err = ErrDuplicate
	msg := protocol.NewTextMessage("peer-1", protocol.GhostMessage_TEXT, "hello")

	eff := model.Update(&protocol.Incoming{Message: msg})
	if eff == nil {
		t.Fatal("❌ expected an effect")
	}
	if next := eff(); next != nil {
		t.Fatalf("❌ save effect returned %T, want nil for a duplicate", next)
	}
}

func TestSaveModelSkipsControlMessages(t *testing.T) {
	t.Parallel()

	for _, typ := range []protocol.GhostMessage_Type{
		protocol.GhostMessage_MEET_UPDATE,
		protocol.GhostMessage_SUBSCRIBE,
		protocol.GhostMessage_UNSUBSCRIBE,
		protocol.GhostMessage_SPEC,
		protocol.GhostMessage_ACK,
	} {
		t.Run(typ.String(), func(t *testing.T) {
			t.Parallel()

			model, rec := newTestSaveModel(t)
			if eff := model.Update(&protocol.Incoming{Message: &protocol.GhostMessage{
				Type:     typ,
				Id:       testUUID,
				SenderId: "peer-1",
			}}); eff != nil {
				t.Fatal("❌ expected no effect for a control message")
			}
			if len(rec.records) != 0 {
				t.Fatalf("❌ records = %d, want 0", len(rec.records))
			}
		})
	}
}

func TestNewSaveModelRejectsNil(t *testing.T) {
	t.Parallel()

	if _, err := NewSaveModel(nil); err == nil {
		t.Fatal("❌ NewSaveModel(nil) succeeded, want error")
	}
}
