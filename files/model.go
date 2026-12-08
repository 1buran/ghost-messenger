package files

import (
	"errors"

	"github.com/1buran/ghost-messenger/core"
	"github.com/1buran/ghost-messenger/domain"
	"github.com/1buran/ghost-messenger/htmlpart"
	"github.com/1buran/ghost-messenger/logging"
	"github.com/1buran/ghost-messenger/protocol"
	"github.com/1buran/ghost-messenger/types"
)

// logger is the package logger for incoming file transfer failures.
var logger = logging.New("files")

// acker acknowledges a stored message to the transport peer that sent it.
type acker interface {
	SendAck(msgID string, to types.PeerID, peer types.GhostID) error
}

// fileRepo stores an incoming FILE message and reports its local file state.
type fileRepo interface {
	SaveFileTransfer(in *protocol.Incoming) (FileTransfer, error)
	File(fileID string) (FileTransfer, error)
	Ready(fileID string) bool
}

// notifier publishes FILE rows, their notification preview and progress.
type notifier interface {
	NotifyFile(file htmlpart.File, from string, peer types.GhostID)
	NotifyIncomingMessage(alias, text string, peer types.GhostID)
	NotifyFileProgress(id string, percent int)
	NotifyFileReady(file htmlpart.File)
}

// aliaser resolves the local display name of a peer.
type aliaser interface {
	Alias(id types.GhostID) string
}

// Model stores incoming FILE messages, publishes their rows and acknowledges
// them only after the store succeeds. It implements core.Model.
type Model struct {
	repo   fileRepo
	ack    acker
	notify notifier
	alias  aliaser
}

// NewModel returns a Model. All dependencies must be non-nil.
func NewModel(repo fileRepo, ack acker, notify notifier, alias aliaser) (*Model, error) {
	switch {
	case repo == nil:
		return nil, errors.New("file transfer repo is nil")
	case ack == nil:
		return nil, errors.New("acker is nil")
	case notify == nil:
		return nil, errors.New("notifier is nil")
	case alias == nil:
		return nil, errors.New("aliaser is nil")
	}
	return &Model{repo: repo, ack: ack, notify: notify, alias: alias}, nil
}

// Update implements core.Model.
func (m *Model) Update(msg core.Msg) core.Effect {
	switch msg := msg.(type) {
	case TransmitComplete:
		return func() core.Msg {
			if msg.Percent < 100 || !m.repo.Ready(msg.ID) {
				m.notify.NotifyFileProgress(msg.ID, msg.Percent)
				return nil
			}
			ft, err := m.repo.File(msg.ID)
			if err != nil {
				m.notify.NotifyFileProgress(msg.ID, msg.Percent)
				return nil
			}
			m.notify.NotifyFileReady(htmlpart.File{
				ID:      ft.ID,
				Name:    ft.Name,
				Size:    domain.FileSize(ft.Size),
				Caption: ft.Caption,
				Percent: 100,
				Ready:   true,
				Icon:    htmlpart.FileIcon(ft.MIME, ft.Name),
				Media:   htmlpart.FileMedia(ft.MIME),
			})
			return nil
		}
	case *protocol.Incoming:
		in := msg
		if in == nil || in.Message == nil {
			return nil
		}
		if in.Message.GetType() != protocol.GhostMessage_FILE {
			return nil
		}

		return func() core.Msg {
			ft, err := m.repo.SaveFileTransfer(in)
			if err != nil {
				logger.Warn("failed to save incoming file transfer",
					"peer", in.Message.SenderID(), "id", in.Message.GetId(), "error", err)
				return nil
			}
			m.notifyFile(ft)
			to := types.PeerID(in.Peer.String())
			if to == "" {
				logger.Warn("incoming file transfer has no transport peer",
					"peer", ft.Peer, "id", in.Message.GetId())
				return nil
			}
			if err := m.ack.SendAck(in.Message.GetId(), to, in.Message.SenderID()); err != nil {
				logger.Warn("failed to acknowledge incoming file transfer",
					"peer", to, "id", in.Message.GetId(), "error", err)
			}
			return nil
		}
	default:
		return nil
	}
}

// notifyFile publishes the stored descriptor. The transfer has not started
// yet, so a fresh row carries the placeholder progress; a redelivered FILE
// whose final file is already stored carries the completed state.
func (m *Model) notifyFile(ft FileTransfer) {
	alias := m.alias.Alias(ft.Peer)
	ready := m.repo.Ready(ft.ID)
	percent := htmlpart.PendingPercent
	if ready {
		percent = 100
	}
	m.notify.NotifyFile(htmlpart.File{
		ID:      ft.ID,
		Name:    ft.Name,
		Size:    domain.FileSize(ft.Size),
		Caption: ft.Caption,
		Percent: percent,
		Ready:   ready,
		Icon:    htmlpart.FileIcon(ft.MIME, ft.Name),
		Media:   htmlpart.FileMedia(ft.MIME),
	}, alias, ft.Peer)
	m.notify.NotifyIncomingMessage(alias, "File: "+ft.Name, ft.Peer)
}
