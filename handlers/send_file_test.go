package handlers

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/1buran/ghost-messenger/core"
	"github.com/1buran/ghost-messenger/messages"
	"github.com/1buran/ghost-messenger/protocol"
	"github.com/1buran/ghost-messenger/transfer"
	"github.com/1buran/ghost-messenger/types"
)

type fakeFileMessages struct {
	item   messages.Message
	peerID types.PeerID
	err    error
}

func (f fakeFileMessages) File(string) (messages.Message, error) { return f.item, f.err }

func (f fakeFileMessages) PeerID(types.GhostID) types.PeerID { return f.peerID }

type fakeFileCursor struct {
	key string
	off int64
	ok  bool
	err error
}

func (f *fakeFileCursor) Load(key string) (int64, bool, error) {
	f.key = key
	return f.off, f.ok, f.err
}

type fakeFileSender struct {
	start int64
	t     transfer.Transfer
	data  []byte
	err   error
}

func (f *fakeFileSender) Send(_ context.Context, t transfer.Transfer, src transfer.Source) error {
	f.t = t
	if f.err != nil {
		return f.err
	}
	buf := make([]byte, t.Size-f.start)
	n, err := src.ReadAt(buf, f.start)
	f.data = buf[:n]
	return err
}

func TestSendFileStart(t *testing.T) {
	t.Parallel()

	dispatcher, capture := newCaptureDispatcher(t)
	peer := newPeerID(t)
	const id = "11111111-1111-4111-8111-111111111111"

	body := `{"id":"` + id + `","targetID":"` + string(peer) + `","name":"film.mkv","size":10,` +
		`"mime":"video/x-matroska","caption":"the film"}`
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/send-file/start", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rr := httptest.NewRecorder()

	SendFileStart(dispatcher, savedContacts{types.GhostID(peer): true})(rr, req)

	if rr.Code != http.StatusAccepted {
		t.Fatalf("❌ status = %d, want 202: %s", rr.Code, rr.Body.String())
	}
	msg, ok := waitCapture(t, capture.got).(messages.OutgoingFile)
	if !ok {
		t.Fatalf("❌ dispatched %T, want messages.OutgoingFile", msg)
	}
	if msg.ID != id || msg.To != types.GhostID(peer) || msg.Caption != "the film" {
		t.Fatalf("❌ outgoing file = %+v", msg)
	}
	if msg.Descriptor.GetName() != "film.mkv" || msg.Descriptor.GetSize() != 10 {
		t.Fatalf("❌ descriptor = %+v", msg.Descriptor)
	}
}

func TestSendFileStartRejectsUnknownContact(t *testing.T) {
	t.Parallel()

	const id = "11111111-1111-4111-8111-111111111111"
	body := `{"id":"` + id + `","targetID":"peer-1","name":"film.mkv","size":10}`
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/send-file/start", strings.NewReader(body))
	rr := httptest.NewRecorder()

	SendFileStart(core.NewDispatcher(), savedContacts{})(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Fatalf("❌ status = %d, want 400", rr.Code)
	}
}

func TestSendFileBody(t *testing.T) {
	t.Parallel()

	peer := newPeerID(t)
	senderID := types.GhostID("peer-1")
	const id = "11111111-1111-4111-8111-111111111111"
	desc := &protocol.GhostFileTransfer{Name: "film.mkv", Size: 10, Mime: "video/x-matroska"}
	item := messages.Message{
		Peer:   senderID,
		Status: messages.Delivered,
		Data:   fileMessageData(t, id, string(senderID), desc),
	}
	cursor := &fakeFileCursor{off: 2, ok: true}
	sender := &fakeFileSender{start: 2}

	rr := httptest.NewRecorder()
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPut,
		"/send-file/body?id="+id+"&offset=2", bytes.NewReader([]byte("abcdefgh")))
	SendFileBody(fakeFileMessages{item: item, peerID: types.PeerID(peer)}, cursor, sender)(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("❌ status = %d, want 200: %s", rr.Code, rr.Body.String())
	}
	if string(sender.data) != "abcdefgh" {
		t.Fatalf("❌ streamed data = %q, want abcdefgh", sender.data)
	}
	if sender.t.ID != id || sender.t.Peer.String() != string(peer) || sender.t.PeerKey != string(senderID) || sender.t.Size != 10 {
		t.Fatalf("❌ transfer = %+v", sender.t)
	}
	if len(sender.t.SHA) != 0 {
		t.Fatalf("❌ transfer sha = %x, want empty", sender.t.SHA)
	}
}

func TestSendFileBodyWrongOffset(t *testing.T) {
	t.Parallel()

	peer := newPeerID(t)
	const id = "11111111-1111-4111-8111-111111111111"
	desc := &protocol.GhostFileTransfer{Name: "film.mkv", Size: 10}
	item := messages.Message{
		Peer:   types.GhostID(peer),
		Status: messages.Delivered,
		Data:   fileMessageData(t, id, string(peer), desc),
	}
	cursor := &fakeFileCursor{off: 3, ok: true}
	sender := &fakeFileSender{start: 3}

	rr := httptest.NewRecorder()
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPut,
		"/send-file/body?id="+id+"&offset=2", bytes.NewReader([]byte("abcdefg")))
	SendFileBody(fakeFileMessages{item: item}, cursor, sender)(rr, req)

	if rr.Code != http.StatusConflict {
		t.Fatalf("❌ status = %d, want 409: %s", rr.Code, rr.Body.String())
	}
	if len(sender.data) != 0 {
		t.Fatalf("❌ streamed %d bytes, want none", len(sender.data))
	}
}

func TestSendFileBodyWaitsForDescriptor(t *testing.T) {
	t.Parallel()

	peer := newPeerID(t)
	const id = "11111111-1111-4111-8111-111111111111"
	desc := &protocol.GhostFileTransfer{Name: "film.mkv", Size: 10}
	item := messages.Message{
		Peer:   types.GhostID(peer),
		Status: messages.Queued,
		Data:   fileMessageData(t, id, string(peer), desc),
	}

	rr := httptest.NewRecorder()
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPut,
		"/send-file/body?id="+id+"&offset=0", bytes.NewReader([]byte("0123456789")))
	SendFileBody(fakeFileMessages{item: item}, &fakeFileCursor{}, &fakeFileSender{})(rr, req)

	if rr.Code != http.StatusConflict {
		t.Fatalf("❌ status = %d, want 409: %s", rr.Code, rr.Body.String())
	}
	if !strings.Contains(rr.Body.String(), `"status":"queued"`) {
		t.Fatalf("❌ response = %s, want the queued status", rr.Body.String())
	}
}

func fileMessageData(t *testing.T, id, sender string, desc *protocol.GhostFileTransfer) []byte {
	t.Helper()

	blob, err := proto.Marshal(desc)
	if err != nil {
		t.Fatalf("❌ failed to marshal descriptor: %v", err)
	}
	data, err := proto.Marshal(&protocol.GhostMessage{
		Id:        id,
		SenderId:  sender,
		Type:      protocol.GhostMessage_FILE,
		Timestamp: 1,
		Blob:      blob,
	})
	if err != nil {
		t.Fatalf("❌ failed to marshal file message: %v", err)
	}
	return data
}
