package messages

import (
	"testing"

	"github.com/libp2p/go-libp2p/core/peer"

	"github.com/1buran/ghost-messenger/protocol"
	"github.com/1buran/ghost-messenger/types"
)

var testTransportPeer = types.PeerID(peer.ID("device-1").String())

func TestAckModelAcksSupportedTypes(t *testing.T) {
	t.Parallel()

	for _, typ := range []protocol.GhostMessage_Type{
		protocol.GhostMessage_TEXT,
		protocol.GhostMessage_HTML,
		protocol.GhostMessage_IMAGE,
		protocol.GhostMessage_SUBSCRIBE,
		protocol.GhostMessage_UNSUBSCRIBE,
	} {
		t.Run(typ.String(), func(t *testing.T) {
			t.Parallel()

			acker := &fakeAcker{}
			model, err := NewAckModel(acker)
			if err != nil {
				t.Fatal("❌", err)
			}

			eff := model.Update(ackIncoming(&protocol.GhostMessage{
				Type:     typ,
				Id:       testUUID,
				Text:     "ghost-room-news",
				SenderId: "peer-1",
			}))
			if eff == nil {
				t.Fatal("❌ expected an effect")
			}
			drain(t, model, eff)

			if !acker.called || acker.msgID != testUUID || acker.to != testTransportPeer {
				t.Fatalf("❌ SendAck(%q, %q), want (%q, device-1)", acker.msgID, acker.to, testUUID)
			}
		})
	}
}

func TestAckModelAcksValidReaction(t *testing.T) {
	t.Parallel()

	acker := &fakeAcker{}
	model, err := NewAckModel(acker)
	if err != nil {
		t.Fatal("❌", err)
	}

	eff := model.Update(ackIncoming(&protocol.GhostMessage{
		Type:     protocol.GhostMessage_REACTION,
		Id:       testUUID,
		Text:     testUUID,
		Blob:     []byte("heart"),
		SenderId: "peer-1",
	}))
	if eff == nil {
		t.Fatal("❌ expected an effect")
	}
	drain(t, model, eff)

	if !acker.called || acker.msgID != testUUID || acker.to != testTransportPeer {
		t.Fatalf("❌ SendAck(%q, %q), want (%q, device-1)", acker.msgID, acker.to, testUUID)
	}
}

func TestAckModelAcksReactionRemoval(t *testing.T) {
	t.Parallel()

	acker := &fakeAcker{}
	model, err := NewAckModel(acker)
	if err != nil {
		t.Fatal("❌", err)
	}

	eff := model.Update(ackIncoming(&protocol.GhostMessage{
		Type:     protocol.GhostMessage_REACTION_DELETE,
		Id:       testUUID,
		Text:     testUUID,
		SenderId: "peer-1",
	}))
	if eff == nil {
		t.Fatal("❌ expected an effect")
	}
	drain(t, model, eff)

	if !acker.called || acker.msgID != testUUID || acker.to != testTransportPeer {
		t.Fatalf("❌ SendAck(%q, %q), want (%q, device-1)", acker.msgID, acker.to, testUUID)
	}
}

func TestAckModelAcksDeletion(t *testing.T) {
	t.Parallel()

	acker := &fakeAcker{}
	model, err := NewAckModel(acker)
	if err != nil {
		t.Fatal("❌", err)
	}

	eff := model.Update(ackIncoming(&protocol.GhostMessage{
		Type:     protocol.GhostMessage_DELETE,
		Id:       testUUID,
		Text:     testUUID,
		SenderId: "peer-1",
	}))
	if eff == nil {
		t.Fatal("❌ expected an effect")
	}
	drain(t, model, eff)

	if !acker.called || acker.msgID != testUUID || acker.to != testTransportPeer {
		t.Fatalf("❌ SendAck(%q, %q), want (%q, device-1)", acker.msgID, acker.to, testUUID)
	}
}

func TestAckModelAcksEdit(t *testing.T) {
	t.Parallel()

	acker := &fakeAcker{}
	model, err := NewAckModel(acker)
	if err != nil {
		t.Fatal("❌", err)
	}

	eff := model.Update(ackIncoming(&protocol.GhostMessage{
		Type:     protocol.GhostMessage_EDIT,
		Id:       testUUID,
		Text:     testUUID,
		SenderId: "peer-1",
	}))
	if eff == nil {
		t.Fatal("❌ expected an effect")
	}
	drain(t, model, eff)

	if !acker.editCalled || acker.called || acker.msgID != testUUID || acker.to != testTransportPeer {
		t.Fatalf("❌ SendEditAck(%q, %q), want (%q, device-1)", acker.msgID, acker.to, testUUID)
	}
}

func TestAckModelSkipsInvalidReaction(t *testing.T) {
	t.Parallel()

	acker := &fakeAcker{}
	model, err := NewAckModel(acker)
	if err != nil {
		t.Fatal("❌", err)
	}

	if eff := model.Update(ackIncoming(&protocol.GhostMessage{
		Type:     protocol.GhostMessage_REACTION,
		Id:       testUUID,
		Text:     "bad",
		Blob:     []byte("heart"),
		SenderId: "peer-1",
	})); eff != nil {
		t.Fatal("❌ expected no effect for an invalid reaction")
	}
	if acker.called {
		t.Fatal("❌ unexpected ACK")
	}
}

func TestAckModelSkipsOtherTypes(t *testing.T) {
	t.Parallel()

	for _, typ := range []protocol.GhostMessage_Type{
		protocol.GhostMessage_MEET_UPDATE,
		protocol.GhostMessage_ACK,
		protocol.GhostMessage_EDIT_ACK,
		protocol.GhostMessage_SPEC,
	} {
		t.Run(typ.String(), func(t *testing.T) {
			t.Parallel()

			acker := &fakeAcker{}
			model, err := NewAckModel(acker)
			if err != nil {
				t.Fatal("❌", err)
			}

			if eff := model.Update(ackIncoming(&protocol.GhostMessage{
				Type:     typ,
				Id:       testUUID,
				SenderId: "peer-1",
			})); eff != nil {
				t.Fatal("❌ expected no effect")
			}
			if acker.called || acker.editCalled {
				t.Fatal("❌ unexpected ACK")
			}
		})
	}
}

func TestAckModelSkipsInvalidRoom(t *testing.T) {
	t.Parallel()

	for _, typ := range []protocol.GhostMessage_Type{
		protocol.GhostMessage_SUBSCRIBE,
		protocol.GhostMessage_UNSUBSCRIBE,
	} {
		t.Run(typ.String(), func(t *testing.T) {
			t.Parallel()

			acker := &fakeAcker{}
			model, err := NewAckModel(acker)
			if err != nil {
				t.Fatal("❌", err)
			}

			if eff := model.Update(ackIncoming(&protocol.GhostMessage{
				Type:     typ,
				Id:       testUUID,
				Text:     "not-a-room",
				SenderId: "peer-1",
			})); eff != nil {
				t.Fatal("❌ expected no effect for an invalid room")
			}
			if acker.called {
				t.Fatal("❌ unexpected ACK")
			}
		})
	}
}

func ackIncoming(msg *protocol.GhostMessage) *protocol.Incoming {
	return &protocol.Incoming{Message: msg, Peer: "device-1"}
}

func TestNewAckModelRejectsNil(t *testing.T) {
	t.Parallel()

	if _, err := NewAckModel(nil); err == nil {
		t.Fatal("❌ NewAckModel(nil) succeeded, want error")
	}
}
