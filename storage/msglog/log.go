package msglog

import (
	"context"
	"errors"
	"sync"

	"github.com/1buran/ghost-messenger/logging"
	msglog "github.com/1buran/ghost-messenger/msglog"
	"github.com/1buran/ghost-messenger/protocol"
	"github.com/1buran/ghost-messenger/types"
)

const logQueueLimit = 100

// logger reports failures of the background msglog writer.
var logger = logging.New("msglog")

// ErrClosed is returned when a task is sent to a stopped log.
var ErrClosed = errors.New("msglog is closed")

// task is one unit of work processed by the single log writer.
type task interface {
	run(*Repo)
}

// appendTask appends an event that is already built and signed.
type appendTask struct {
	event     *protocol.GhostMessagesLog
	result    chan error
	notify    bool
	onSuccess func(types.GhostID)
}

func (c appendTask) run(repo *Repo) {
	err := repo.appendEvent(c.event)
	if c.result != nil {
		c.result <- err
	}
	if err != nil {
		logger.Error("failed to append msglog entry",
			"chat", c.event.GetChatId(), "error", err)
		return
	}
	if c.notify && c.onSuccess != nil {
		c.onSuccess(types.GhostID(c.event.GetChatId()))
	}
}

// createTask creates and appends an outgoing event.
type createTask struct {
	chat      types.GhostID
	device    types.PeerID
	account   types.GhostID
	messageID string
	gen       uint64
	build     msglog.Builder
	result    chan createResult
	onSuccess func(types.GhostID)
}

func (c createTask) run(repo *Repo) {
	event, err := repo.createEvent(
		c.chat, c.device, c.account, c.messageID, c.gen, c.build,
	)
	if err != nil {
		logger.Error("failed to create msglog entry",
			"chat", c.chat, "error", err)
	} else if c.onSuccess != nil {
		c.onSuccess(c.chat)
	}
	c.result <- createResult{event: event, err: err}
}

type createResult struct {
	event *protocol.GhostMessagesLog
	err   error
}

// Log serializes msglog mutations in one goroutine.
type Log struct {
	repo     *Repo
	seen     seenRepo
	origin   originRepo
	tasks    chan task
	stop     chan struct{}
	done     chan struct{}
	once     sync.Once
	observer func(types.GhostID)
}

// NewLog returns a msglog writer backed by repo. observer is called from the
// writer goroutine after a local append and must not block.
func NewLog(repo *Repo, observer func(types.GhostID)) *Log {
	return &Log{
		repo:     repo,
		seen:     seenRepo{db: repo.db},
		origin:   originRepo{db: repo.db},
		tasks:    make(chan task, logQueueLimit),
		stop:     make(chan struct{}),
		done:     make(chan struct{}),
		observer: observer,
	}
}

// Run processes log tasks until ctx is canceled or Shutdown is called.
func (l *Log) Run(ctx context.Context) {
	defer close(l.done)
	for {
		select {
		case <-ctx.Done():
			l.drain()
			return
		case <-l.stop:
			l.drain()
			return
		case t := <-l.tasks:
			t.run(l.repo)
		}
	}
}

// Shutdown stops accepting tasks, drains the queue and waits for the writer.
func (l *Log) Shutdown() {
	l.once.Do(func() { close(l.stop) })
	<-l.done
}

// Append queues an already built event for the append-only log.
func (l *Log) Append(event *protocol.GhostMessagesLog) error {
	if _, err := validateEvent(event); err != nil {
		return err
	}
	return l.enqueue(appendTask{
		event: cloneEvent(event), notify: true, onSuccess: l.observer,
	})
}

// AppendWait appends an already built event and waits for the writer.
func (l *Log) AppendWait(event *protocol.GhostMessagesLog) error {
	if _, err := validateEvent(event); err != nil {
		return err
	}
	result := make(chan error, 1)
	if err := l.enqueue(appendTask{event: cloneEvent(event), result: result}); err != nil {
		return err
	}
	return <-result
}

// Create allocates the next origin sequence for the local device and stores an
// event built with that sequence. It waits for the writer so the caller can
// send exactly the signed payload that was stored.
func (l *Log) Create(
	chat types.GhostID,
	device types.PeerID,
	account types.GhostID,
	messageID string,
	build msglog.Builder,
) (*protocol.GhostMessagesLog, error) {
	gen, err := l.origin.gen()
	if err != nil {
		return nil, err
	}

	result := make(chan createResult, 1)
	t := createTask{
		chat:      chat,
		device:    device,
		account:   account,
		messageID: messageID,
		gen:       gen,
		build:     build,
		result:    result,
		onSuccess: l.observer,
	}
	if err := l.enqueue(t); err != nil {
		return nil, err
	}
	res := <-result
	return res.event, res.err
}

// Event returns the stored event of messageID. Reads use the current
// committed state and do not wait for queued writes.
func (l *Log) Event(chat types.GhostID, messageID string) (*protocol.GhostMessagesLog, error) {
	return l.repo.Event(chat, messageID)
}

// Load returns up to limit events not covered by seen, skipping have.
func (l *Log) Load(
	chat types.GhostID,
	seen map[OriginKey]uint64,
	have HaveSet,
	limit int,
) ([]*protocol.GhostMessagesLog, error) {
	return l.repo.Load(chat, seen, have, limit)
}

// SeenVector returns the contiguous origin sequences known for chat.
func (l *Log) SeenVector(chat types.GhostID) (map[OriginKey]uint64, error) {
	return l.seen.vector(chat)
}

// MoveSeenUp moves the contiguous sequence of one origin up after an event
// has been appended.
func (l *Log) MoveSeenUp(chat types.GhostID, origin OriginKey) (uint64, error) {
	return l.seen.moveUp(chat, origin)
}

// SkipSeen marks a revoked origin sequence as seen without appending its
// event, so the provider stops sending history that can no longer be verified.
func (l *Log) SkipSeen(chat types.GhostID, origin OriginKey, seq uint64) error {
	return l.seen.set(chat, origin, seq)
}

// Have returns the origin sequences stored above seen.
func (l *Log) Have(chat types.GhostID, seen map[OriginKey]uint64) (HaveSet, error) {
	return l.repo.Have(chat, seen)
}

// enqueue blocks when the queue is full, applying backpressure instead of
// dropping events. Events sent after shutdown are rejected.
func (l *Log) enqueue(t task) error {
	select {
	case <-l.stop:
		return ErrClosed
	case <-l.done:
		return ErrClosed
	default:
	}

	select {
	case l.tasks <- t:
		return nil
	case <-l.stop:
		return ErrClosed
	case <-l.done:
		return ErrClosed
	}
}

func (l *Log) drain() {
	for {
		select {
		case t := <-l.tasks:
			t.run(l.repo)
		default:
			return
		}
	}
}
