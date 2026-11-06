package chat

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/1buran/ghost-messenger/logging"
	"github.com/1buran/ghost-messenger/messages"
	"github.com/1buran/ghost-messenger/protocol"
	"github.com/1buran/ghost-messenger/types"
)

type fakeChannel struct {
	msg  *protocol.GhostMessage
	data []byte
	to   types.PeerID
	err  error
}

func (f *fakeChannel) Send(_ context.Context, data []byte, to types.PeerID) error {
	f.data = data
	f.msg = &protocol.GhostMessage{}
	if err := proto.Unmarshal(data, f.msg); err != nil {
		return err
	}
	f.to = to
	return f.err
}

type fakeRepo struct {
	peer  types.PeerID
	alias string
}

func (f *fakeRepo) PeerID(types.GhostID) types.PeerID { return f.peer }
func (f *fakeRepo) Alias(types.GhostID) string        { return f.alias }

type fakeNotifier struct {
	sendID    string
	sendText  any
	sendTo    types.GhostID
	sendAlias string

	imageID    string
	imageBs64  string
	imageTitle string
	imageTo    types.GhostID
	imageAlias string

	forwardID    string
	forwardNote  string
	forwardInner *protocol.GhostMessage
	forwardTo    types.GhostID
	forwardAlias string

	alertText string
	failedID  string
}

func (f *fakeNotifier) NotifySend(msgID string, text any, to types.GhostID, alias string) {
	f.sendID, f.sendText, f.sendTo, f.sendAlias = msgID, text, to, alias
}

func (f *fakeNotifier) NotifySendImage(msgID, bs64, title string, to types.GhostID, alias string) {
	f.imageID, f.imageBs64, f.imageTitle, f.imageTo, f.imageAlias = msgID, bs64, title, to, alias
}

func (f *fakeNotifier) NotifySendForward(msgID, note string, inner *protocol.GhostMessage, to types.GhostID, alias string) {
	f.forwardID, f.forwardNote, f.forwardInner, f.forwardTo, f.forwardAlias = msgID, note, inner, to, alias
}

func (f *fakeNotifier) NotifyAlert(text string) { f.alertText = text }

func (f *fakeNotifier) NotifyFailed(msgID string) { f.failedID = msgID }

type savedMessage struct {
	peer      types.GhostID
	direction messages.Direction
	status    messages.Status
	data      []byte
	msg       *protocol.GhostMessage
}

type fakeStore struct {
	records []savedMessage
	err     error

	statuses  map[string]messages.Status
	statusErr error

	raw map[string][]byte
}

func (f *fakeStore) SaveMessage(peer types.GhostID, id, data []byte, status messages.Status, direction messages.Direction) ([]byte, error) {
	msg := &protocol.GhostMessage{}
	if err := proto.Unmarshal(data, msg); err != nil {
		return nil, err
	}
	f.records = append(f.records, savedMessage{peer: peer, direction: direction, status: status, data: data, msg: msg})
	return []byte("suffix"), f.err
}

func (f *fakeStore) RawMessage(id []byte) ([]byte, error) {
	body, ok := f.raw[string(id)]
	if !ok {
		return nil, errors.New("message not found")
	}
	return body, nil
}

func (f *fakeStore) UpdateMessageStatus(id []byte, update func(current messages.Status) messages.Status) error {
	if f.statusErr != nil {
		return f.statusErr
	}
	if f.statuses == nil {
		f.statuses = make(map[string]messages.Status)
	}
	key := string(id)
	f.statuses[key] = update(f.statuses[key])
	return nil
}

func newTestService() (Service, *fakeChannel, *fakeRepo, *fakeNotifier, *fakeStore) {
	channel := &fakeChannel{}
	repo := &fakeRepo{peer: "peer-1", alias: "Alice"}
	notify := &fakeNotifier{}
	rec := &fakeStore{raw: make(map[string][]byte)}
	svc := NewService("me", "Me", channel, repo, time.Second, notify, rec)
	return svc, channel, repo, notify, rec
}

func TestServiceSendText(t *testing.T) {
	t.Parallel()

	svc, channel, _, notify, rec := newTestService()

	id, err := svc.SendText("<b>hi</b>\nline2", "ghost-1")
	if err != nil {
		t.Fatal("❌", err)
	}

	if id == "" {
		t.Fatal("❌ SendText returned an empty message ID")
	}
	if channel.to != "peer-1" {
		t.Fatalf("❌ channel.to = %q, want peer-1", channel.to)
	}
	if channel.msg == nil || channel.msg.GetType() != protocol.GhostMessage_TEXT {
		t.Fatalf("❌ channel.msg = %v, want a TEXT message", channel.msg)
	}
	if got := channel.msg.GetText(); got != "<b>hi</b>\nline2" {
		t.Fatalf("❌ channel message text = %q, want the original text", got)
	}
	if got := fmt.Sprint(notify.sendText); !strings.Contains(got, "&lt;b&gt;hi&lt;/b&gt;<br>line2") {
		t.Fatalf("❌ NotifySend text = %s, want escaped text", got)
	}
	if notify.sendTo != "ghost-1" || notify.sendAlias != "Alice" {
		t.Fatalf("❌ NotifySend(%q, %q), want (ghost-1, Alice)", notify.sendTo, notify.sendAlias)
	}
	if len(rec.records) != 1 || !bytes.Equal(rec.records[0].data, channel.data) {
		t.Fatal("❌ stored and sent message payloads differ")
	}
}

func TestServiceSendRawHTML(t *testing.T) {
	t.Parallel()

	svc, channel, _, notify, _ := newTestService()

	_, err := svc.SendRawHTML("<b>hi</b>\n<b>there</b>", "ghost-1")
	if err != nil {
		t.Fatal("❌", err)
	}

	if channel.msg == nil || channel.msg.GetType() != protocol.GhostMessage_HTML {
		t.Fatalf("❌ channel.msg = %v, want an HTML message", channel.msg)
	}
	if got := channel.msg.GetText(); strings.Contains(got, "\n") {
		t.Fatalf("❌ channel message text contains a newline: %q", got)
	}
	if got := fmt.Sprint(notify.sendText); got != "<b>hi</b><b>there</b>" {
		t.Fatalf("❌ NotifySend text = %s, want newlines removed", got)
	}
}

func TestServiceSendImage(t *testing.T) {
	t.Parallel()

	svc, channel, _, notify, _ := newTestService()

	svc.SendImage([]byte{1, 2, 3}, "pic", "ghost-1")

	if channel.msg == nil || channel.msg.GetType() != protocol.GhostMessage_IMAGE {
		t.Fatalf("❌ channel.msg = %v, want an IMAGE message", channel.msg)
	}
	if len(channel.msg.GetBlob()) != 3 {
		t.Fatalf("❌ blob length = %d, want 3", len(channel.msg.GetBlob()))
	}
	if notify.imageBs64 != "AQID" || notify.imageTitle != "pic" || notify.imageTo != "ghost-1" {
		t.Fatalf("❌ NotifySendImage(%q, %q, %q), want (AQID, pic, ghost-1)",
			notify.imageBs64, notify.imageTitle, notify.imageTo)
	}
}

func TestServiceRecordsUserMessages(t *testing.T) {
	t.Parallel()

	svc, _, _, _, rec := newTestService()

	if _, err := svc.SendText("hello", "ghost-1"); err != nil {
		t.Fatal("❌", err)
	}
	if _, err := svc.SendRawHTML("<b>hi</b>", "ghost-1"); err != nil {
		t.Fatal("❌", err)
	}
	svc.SendImage([]byte{1, 2, 3}, "pic", "ghost-1")

	if len(rec.records) != 3 {
		t.Fatalf("❌ recorded %d messages, want 3", len(rec.records))
	}

	kinds := []protocol.GhostMessage_Type{
		protocol.GhostMessage_TEXT,
		protocol.GhostMessage_HTML,
		protocol.GhostMessage_IMAGE,
	}
	for i, want := range kinds {
		entry := rec.records[i]
		if entry.peer != "ghost-1" || entry.direction != messages.Outgoing {
			t.Fatalf("❌ record %d = %+v, want ghost-1 and Outgoing", i, entry)
		}
		if entry.status != messages.Pending {
			t.Fatalf("❌ record %d status = %v, want Pending", i, entry.status)
		}
		if entry.msg.GetType() != want {
			t.Fatalf("❌ record %d type = %v, want %v", i, entry.msg.GetType(), want)
		}
		if got := rec.statuses[entry.msg.GetId()]; got != messages.Sent {
			t.Fatalf("❌ message %d status = %v, want Sent", i, got)
		}
	}
}

func TestServiceMarksFailedSend(t *testing.T) {
	t.Parallel()

	svc, channel, _, notify, rec := newTestService()
	channel.err = errors.New("send refused for status test")

	if _, err := svc.SendText("hello", "ghost-1"); err == nil {
		t.Fatal("❌ SendText succeeded, want error")
	}
	if len(rec.records) != 1 || rec.records[0].status != messages.Pending {
		t.Fatalf("❌ records = %+v, want one Pending record", rec.records)
	}
	if got := rec.statuses[rec.records[0].msg.GetId()]; got != messages.Failed {
		t.Fatalf("❌ failed message status = %v, want Failed", got)
	}
	if notify.failedID != rec.records[0].msg.GetId() {
		t.Fatalf("❌ NotifyFailed(%q), want %q", notify.failedID, rec.records[0].msg.GetId())
	}
}

func TestServiceKeepsTerminalStatus(t *testing.T) {
	t.Parallel()

	for _, status := range []messages.Status{messages.Delivered, messages.Received} {
		t.Run(status.String(), func(t *testing.T) {
			t.Parallel()

			svc, _, _, _, rec := newTestService()
			rec.statuses = map[string]messages.Status{"id-1": status}

			svc.setStatus("id-1", messages.Sent)

			if got := rec.statuses["id-1"]; got != status {
				t.Fatalf("❌ status = %v, want %v", got, status)
			}
		})
	}
}

func TestServiceControlMessages(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		call     func(Service, *fakeChannel) (string, error)
		wantType protocol.GhostMessage_Type
		wantText string
	}{
		{
			name: "meet request",
			call: func(s Service, _ *fakeChannel) (string, error) {
				return "", s.SendMeetRequest("Alice", "ghost-1")
			},
			wantType: protocol.GhostMessage_MEET_REQUEST,
			wantText: "Alice",
		},
		{
			name: "meet accept",
			call: func(s Service, _ *fakeChannel) (string, error) {
				return "", s.SendMeetAccept("Alice", "ghost-1")
			},
			wantType: protocol.GhostMessage_MEET_ACCEPT,
			wantText: "Alice",
		},
		{
			name: "meet decline",
			call: func(s Service, _ *fakeChannel) (string, error) {
				return "", s.SendMeetDecline("Alice", "ghost-1")
			},
			wantType: protocol.GhostMessage_MEET_DECLINE,
			wantText: "Alice",
		},
		{
			name: "meet update",
			call: func(s Service, _ *fakeChannel) (string, error) {
				s.SendMeetUpdate("Alice", "ghost-1")
				return "", nil
			},
			wantType: protocol.GhostMessage_MEET_UPDATE,
			wantText: "Alice",
		},
		{
			name: "bot manifest",
			call: func(s Service, _ *fakeChannel) (string, error) {
				s.SendBotManifest("bWFuaWZlc3Q=", "ghost-1")
				return "", nil
			},
			wantType: protocol.GhostMessage_SPEC,
			wantText: "bWFuaWZlc3Q=",
		},
		{
			name: "subscribe",
			call: func(s Service, _ *fakeChannel) (string, error) {
				return s.SendSubscribe("ghost-room-test", "ghost-1")
			},
			wantType: protocol.GhostMessage_SUBSCRIBE,
			wantText: "ghost-room-test",
		},
		{
			name: "unsubscribe",
			call: func(s Service, _ *fakeChannel) (string, error) {
				return s.SendUnsubscribe("ghost-room-test", "ghost-1"), nil
			},
			wantType: protocol.GhostMessage_UNSUBSCRIBE,
			wantText: "ghost-room-test",
		},
		{
			name: "bot stop",
			call: func(s Service, _ *fakeChannel) (string, error) {
				s.SendBotStop("peer-1", "ghost-1")
				return "", nil
			},
			wantType: protocol.GhostMessage_TEXT,
			wantText: "/stop",
		},
		{
			name: "ack",
			call: func(s Service, _ *fakeChannel) (string, error) {
				return "", s.SendAck("msg-1", "ghost-1")
			},
			wantType: protocol.GhostMessage_ACK,
			wantText: "msg-1",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			svc, channel, _, _, rec := newTestService()

			_, err := tt.call(svc, channel)
			if err != nil {
				t.Fatal("❌", err)
			}
			if len(rec.records) != 0 {
				t.Fatalf("❌ control message was recorded: %+v", rec.records)
			}
			if len(rec.statuses) != 0 {
				t.Fatalf("❌ control message status was recorded: %+v", rec.statuses)
			}
			if channel.msg == nil || channel.msg.GetType() != tt.wantType {
				t.Fatalf("❌ channel.msg type = %v, want %v", channel.msg.GetType(), tt.wantType)
			}
			if got := channel.msg.GetText(); got != tt.wantText {
				t.Fatalf("❌ channel message text = %q, want %q", got, tt.wantText)
			}
		})
	}
}

func TestServiceSendBotStopUsesCapturedPeer(t *testing.T) {
	t.Parallel()

	svc, channel, _, notify, _ := newTestService()

	svc.SendBotStop("peer-2", "ghost-1")

	if channel.to != "peer-2" {
		t.Fatalf("❌ sent to %q, want the captured peer peer-2", channel.to)
	}
	if notify.alertText != "" {
		t.Fatalf("❌ alert = %q, want none for the best-effort stop", notify.alertText)
	}
}

func TestServiceSendFailureAlerts(t *testing.T) {
	t.Parallel()

	var (
		mu     sync.Mutex
		frames []string
	)
	logging.SetSink(func(_ slog.Level, text string) {
		mu.Lock()
		defer mu.Unlock()
		frames = append(frames, text)
	})
	t.Cleanup(func() { logging.SetSink(nil) })

	tests := []struct {
		name      string
		err       error
		wantAlert string
	}{
		{name: "wrapped error", err: fmt.Errorf("❌ send failed: %w", errors.New("boom")), wantAlert: "boom"},
		{name: "plain error", err: errors.New("boom"), wantAlert: "boom"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			svc, channel, _, notify, _ := newTestService()
			channel.err = tt.err

			_, err := svc.SendText("hello", "ghost-1")
			if err == nil {
				t.Fatal("❌ SendText succeeded, want error")
			}
			if notify.alertText != tt.wantAlert {
				t.Fatalf("❌ NotifyAlert(%q), want %q", notify.alertText, tt.wantAlert)
			}

			mu.Lock()
			defer mu.Unlock()
			var logged bool
			for _, frame := range frames {
				if strings.Contains(frame, "✕ failed to send message") &&
					strings.Contains(frame, tt.err.Error()) {
					logged = true
				}
			}
			if !logged {
				t.Fatalf("❌ no failure log frame, frames = %q", frames)
			}
		})
	}
}

func TestServiceForwardsText(t *testing.T) {
	t.Parallel()

	svc, channel, _, notify, rec := newTestService()
	at := time.Date(2026, time.October, 20, 15, 25, 0, 0, time.Local)
	raw, err := proto.Marshal(&protocol.GhostMessage{
		Type:      protocol.GhostMessage_TEXT,
		Id:        "source-id",
		Text:      "hello",
		SenderId:  "peer-1",
		Timestamp: at.Unix(),
	})
	if err != nil {
		t.Fatal("❌", err)
	}
	rec.raw["source-id"] = raw

	svc.Forward([]string{"source-id"}, []types.GhostID{"ghost-1"})

	wantNote := messages.ForwardNote("Alice", at.Unix())
	if channel.msg == nil || channel.msg.GetType() != protocol.GhostMessage_FORWARD {
		t.Fatalf("❌ channel.msg = %v, want a FORWARD message", channel.msg)
	}
	if got := channel.msg.GetText(); got != wantNote {
		t.Fatalf("❌ forward note = %q, want %q", got, wantNote)
	}

	inner := new(protocol.GhostMessage)
	if err := proto.Unmarshal(channel.msg.GetBlob(), inner); err != nil {
		t.Fatal("❌", err)
	}
	if inner.GetType() != protocol.GhostMessage_TEXT || inner.GetText() != "hello" {
		t.Fatalf("❌ inner = %v %q, want TEXT hello", inner.GetType(), inner.GetText())
	}
	if inner.GetId() != "" || inner.GetSenderId() != "" || inner.GetTimestamp() != 0 {
		t.Fatalf("❌ inner metadata leaked: id=%q sender=%q ts=%d", inner.GetId(), inner.GetSenderId(), inner.GetTimestamp())
	}
	if notify.forwardID == "" || notify.forwardNote != wantNote || notify.forwardTo != "ghost-1" {
		t.Fatalf("❌ NotifySendForward = (%q, %q, %q), want a note and ghost-1", notify.forwardID, notify.forwardNote, notify.forwardTo)
	}
	if len(rec.records) != 1 || rec.records[0].msg.GetType() != protocol.GhostMessage_FORWARD {
		t.Fatalf("❌ records = %+v, want one FORWARD", rec.records)
	}
}

func TestServiceFlattensForward(t *testing.T) {
	t.Parallel()

	svc, channel, _, _, rec := newTestService()
	inner := &protocol.GhostMessage{Type: protocol.GhostMessage_HTML, Text: "<div>digest</div>"}
	innerPayload, err := proto.Marshal(inner)
	if err != nil {
		t.Fatal("❌", err)
	}
	source := &protocol.GhostMessage{
		Type: protocol.GhostMessage_FORWARD,
		Text: "Forwarded from Alice · 15:25",
		Blob: innerPayload,
	}
	raw, err := proto.Marshal(source)
	if err != nil {
		t.Fatal("❌", err)
	}
	rec.raw["source-id"] = raw

	svc.Forward([]string{"source-id"}, []types.GhostID{"ghost-1"})

	if channel.msg == nil || channel.msg.GetType() != protocol.GhostMessage_FORWARD {
		t.Fatalf("❌ channel.msg = %v, want a FORWARD message", channel.msg)
	}
	if got := channel.msg.GetText(); got != source.GetText() {
		t.Fatalf("❌ forward note = %q, want the original %q", got, source.GetText())
	}
	forwarded := new(protocol.GhostMessage)
	if err := proto.Unmarshal(channel.msg.GetBlob(), forwarded); err != nil {
		t.Fatal("❌", err)
	}
	if forwarded.GetType() != protocol.GhostMessage_HTML || forwarded.GetText() != inner.GetText() {
		t.Fatalf("❌ forwarded inner = %v %q, want HTML %q", forwarded.GetType(), forwarded.GetText(), inner.GetText())
	}
}

func TestServiceSkipsUnsupportedForward(t *testing.T) {
	t.Parallel()

	svc, channel, _, notify, rec := newTestService()
	raw, err := proto.Marshal(&protocol.GhostMessage{Type: protocol.GhostMessage_ACK, Text: "id"})
	if err != nil {
		t.Fatal("❌", err)
	}
	rec.raw["source-id"] = raw

	svc.Forward([]string{"source-id"}, []types.GhostID{"ghost-1"})

	if channel.msg != nil {
		t.Fatalf("❌ channel.msg = %v, want no message", channel.msg)
	}
	if len(rec.records) != 0 {
		t.Fatalf("❌ records = %+v, want none", rec.records)
	}
	if notify.forwardID != "" {
		t.Fatalf("❌ NotifySendForward was called with %q", notify.forwardID)
	}
}
