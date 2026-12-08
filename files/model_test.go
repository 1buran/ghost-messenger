package files

import (
	"crypto/sha256"
	"errors"
	"slices"
	"testing"

	"github.com/1buran/ghost-messenger/htmlpart"
	"github.com/1buran/ghost-messenger/protocol"
	"github.com/1buran/ghost-messenger/types"
)

func TestModelSavesThenNotifiesAndAcks(t *testing.T) {
	from := testPeer(t)
	sum := sha256.Sum256([]byte("payload"))
	in := testIncoming(t, from, "film.mkv", 18_000_000_000, sum[:], "the film")

	var calls []string
	repo := &fakeFileRepo{calls: &calls, ft: FileTransfer{
		ID:      in.Message.GetId(),
		Peer:    types.GhostID(from.String()),
		Name:    "film.mkv",
		Size:    18_000_000_000,
		Caption: "the film",
	}}
	acker := &fakeAcker{calls: &calls}
	notify := &fakeNotifier{calls: &calls}
	alias := &fakeAliaser{calls: &calls, alias: "Alice"}
	model, err := NewModel(repo, acker, notify, alias)
	if err != nil {
		t.Fatalf("❌ failed to create model: %v", err)
	}

	effect := model.Update(in)
	if effect == nil {
		t.Fatal("❌ file transfer produced no effect")
	}
	effect()

	if !slices.Equal(calls, []string{"save", "alias", "ready", "notify", "notify-incoming", "ack"}) {
		t.Fatalf("❌ calls = %v, want [save alias ready notify notify-incoming ack]", calls)
	}
	if notify.file.ID != in.Message.GetId() || notify.file.Name != "film.mkv" ||
		notify.file.Size != "18.00 GB" || notify.file.Caption != "the film" {
		t.Fatalf("❌ notified file = %+v", notify.file)
	}
	if notify.file.Percent != 50 || notify.file.Ready {
		t.Fatalf("❌ new transfer progress = (%d, %v), want (50, false)", notify.file.Percent, notify.file.Ready)
	}
	if notify.alias != "Alice" || notify.peer != types.GhostID(from.String()) {
		t.Fatalf("❌ notified peer = (%q, %q), want (Alice, %q)", notify.alias, notify.peer, from)
	}
	if notify.preview != "File: film.mkv" {
		t.Fatalf("❌ preview = %q, want File: film.mkv", notify.preview)
	}
	if acker.id != in.Message.GetId() {
		t.Fatalf("❌ ack id = %q, want %q", acker.id, in.Message.GetId())
	}
	if acker.peer != types.PeerID(in.Peer.String()) {
		t.Fatalf("❌ ack peer = %q, want %q", acker.peer, in.Peer)
	}
}

func TestModelMarksRedeliveredCompletedFile(t *testing.T) {
	from := testPeer(t)
	sum := sha256.Sum256([]byte("payload"))
	in := testIncoming(t, from, "film.mkv", 1, sum[:], "")

	var calls []string
	repo := &fakeFileRepo{calls: &calls, ready: true, ft: FileTransfer{
		ID:   in.Message.GetId(),
		Peer: types.GhostID(from.String()),
		Name: "film.mkv",
		Size: 1,
	}}
	notify := &fakeNotifier{calls: &calls}
	model, err := NewModel(repo, &fakeAcker{calls: &calls}, notify, &fakeAliaser{calls: &calls})
	if err != nil {
		t.Fatalf("❌ failed to create model: %v", err)
	}

	effect := model.Update(in)
	if effect == nil {
		t.Fatal("❌ file transfer produced no effect")
	}
	effect()

	if notify.file.Percent != 100 || !notify.file.Ready {
		t.Fatalf("❌ completed transfer progress = (%d, %v), want (100, true)",
			notify.file.Percent, notify.file.Ready)
	}
}

func TestModelDoesNotNotifyOrAckWhenSaveFails(t *testing.T) {
	from := testPeer(t)
	sum := sha256.Sum256([]byte("payload"))
	in := testIncoming(t, from, "file.bin", 1, sum[:], "")

	var calls []string
	repo := &fakeFileRepo{calls: &calls, err: errors.New("boom")}
	acker := &fakeAcker{calls: &calls}
	notify := &fakeNotifier{calls: &calls}
	model, err := NewModel(repo, acker, notify, &fakeAliaser{calls: &calls})
	if err != nil {
		t.Fatalf("❌ failed to create model: %v", err)
	}

	effect := model.Update(in)
	if effect == nil {
		t.Fatal("❌ file transfer produced no effect")
	}
	effect()
	if !slices.Equal(calls, []string{"save"}) {
		t.Fatalf("❌ calls = %v, want [save]", calls)
	}
}

func TestModelAckFailureDoesNotPanic(t *testing.T) {
	from := testPeer(t)
	sum := sha256.Sum256([]byte("payload"))
	in := testIncoming(t, from, "file.bin", 1, sum[:], "")

	var calls []string
	repo := &fakeFileRepo{calls: &calls, ft: FileTransfer{
		ID:   in.Message.GetId(),
		Peer: types.GhostID(from.String()),
		Name: "file.bin",
		Size: 1,
	}}
	acker := &fakeAcker{calls: &calls, err: errors.New("ack failed")}
	model, err := NewModel(repo, acker, &fakeNotifier{calls: &calls}, &fakeAliaser{calls: &calls})
	if err != nil {
		t.Fatalf("❌ failed to create model: %v", err)
	}

	effect := model.Update(in)
	if effect == nil {
		t.Fatal("❌ file transfer produced no effect")
	}
	effect()
	if !slices.Equal(calls, []string{"save", "alias", "ready", "notify", "notify-incoming", "ack"}) {
		t.Fatalf("❌ calls = %v, want the full sequence despite the ack error", calls)
	}
}

func TestModelIgnoresOtherMessages(t *testing.T) {
	from := testPeer(t)
	sum := sha256.Sum256([]byte("payload"))
	in := testIncoming(t, from, "file.bin", 1, sum[:], "")
	in.Message.Type = protocol.GhostMessage_TEXT

	var calls []string
	model, err := NewModel(&fakeFileRepo{calls: &calls}, &fakeAcker{calls: &calls},
		&fakeNotifier{calls: &calls}, &fakeAliaser{calls: &calls})
	if err != nil {
		t.Fatalf("❌ failed to create model: %v", err)
	}

	if effect := model.Update(in); effect != nil {
		t.Fatal("❌ text message produced a file transfer effect")
	}
	if len(calls) != 0 {
		t.Fatalf("❌ calls = %v, want none", calls)
	}
}

func TestModelPublishesReadyFileOnCompletion(t *testing.T) {
	t.Parallel()

	var calls []string
	ft := FileTransfer{
		ID: "file-1", Peer: "peer-1", Name: "film.mkv", Size: 10,
		MIME: "video/x-matroska", Caption: "the film",
	}
	notify := &fakeNotifier{calls: &calls, ready: make(chan htmlpart.File, 1)}
	model, err := NewModel(
		&fakeFileRepo{calls: &calls, ft: ft, ready: true},
		&fakeAcker{calls: &calls}, notify, &fakeAliaser{calls: &calls},
	)
	if err != nil {
		t.Fatalf("❌ failed to create model: %v", err)
	}

	effect := model.Update(TransmitComplete{ID: ft.ID, Percent: 100})
	if effect == nil {
		t.Fatal("❌ completion produced no effect")
	}
	effect()

	select {
	case file := <-notify.ready:
		if file.ID != ft.ID || file.Name != ft.Name || file.Size != "10 B" ||
			file.Percent != 100 || !file.Ready || file.Icon != "file-video" ||
			file.Media != "video" {
			t.Fatalf("❌ ready file = %+v", file)
		}
	default:
		t.Fatal("❌ no ready file published")
	}
}

type fakeFileRepo struct {
	calls *[]string
	ft    FileTransfer
	ready bool
	err   error
}

func (r *fakeFileRepo) SaveFileTransfer(*protocol.Incoming) (FileTransfer, error) {
	*r.calls = append(*r.calls, "save")
	return r.ft, r.err
}

func (r *fakeFileRepo) File(string) (FileTransfer, error) {
	*r.calls = append(*r.calls, "file")
	return r.ft, r.err
}

func (r *fakeFileRepo) Ready(string) bool {
	*r.calls = append(*r.calls, "ready")
	return r.ready
}

type fakeAcker struct {
	calls *[]string
	id    string
	peer  types.PeerID
	err   error
}

func (a *fakeAcker) SendAck(id string, to types.PeerID, peer types.GhostID) error {
	*a.calls = append(*a.calls, "ack")
	a.id = id
	a.peer = to
	return a.err
}

type fakeNotifier struct {
	calls    *[]string
	file     htmlpart.File
	alias    string
	peer     types.GhostID
	preview  string
	progress chan TransmitComplete
	ready    chan htmlpart.File
}

func (n *fakeNotifier) NotifyFile(file htmlpart.File, from string, peer types.GhostID) {
	*n.calls = append(*n.calls, "notify")
	n.file = file
	n.alias = from
	n.peer = peer
}

func (n *fakeNotifier) NotifyIncomingMessage(alias, text string, peer types.GhostID) {
	*n.calls = append(*n.calls, "notify-incoming")
	n.alias = alias
	n.peer = peer
	n.preview = text
}

func (n *fakeNotifier) NotifyFileProgress(id string, percent int) {
	if n.progress == nil {
		return
	}
	n.progress <- TransmitComplete{ID: id, Percent: percent}
}

func (n *fakeNotifier) NotifyFileReady(file htmlpart.File) {
	if n.ready == nil {
		return
	}
	n.ready <- file
}

type fakeAliaser struct {
	calls *[]string
	alias string
}

func (a *fakeAliaser) Alias(types.GhostID) string {
	*a.calls = append(*a.calls, "alias")
	return a.alias
}
