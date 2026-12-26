// Package msgsync serves and pulls the append-only msglog between a device and
// its other devices or chat peers.
package msgsync

import (
	"context"
	"errors"
	"fmt"

	"google.golang.org/protobuf/encoding/protowire"
	"google.golang.org/protobuf/proto"

	"github.com/1buran/ghost-messenger/domain"
	"github.com/1buran/ghost-messenger/identity"
	"github.com/1buran/ghost-messenger/logging"
	"github.com/1buran/ghost-messenger/protocol"
	storemsglog "github.com/1buran/ghost-messenger/storage/msglog"
	"github.com/1buran/ghost-messenger/types"
)

var logger = logging.New("msgsync")

// ErrUnauthorized reports a sync peer that may not access the chat.
var ErrUnauthorized = errors.New("msg sync peer is not authorized")

// Loader serves stored log events for one chat.
type Loader func(
	chat types.GhostID,
	seen map[storemsglog.OriginKey]uint64,
	have storemsglog.HaveSet,
	limit int,
) ([]*protocol.GhostMessagesLog, error)

// Devices verifies device certificates by transport peer ID.
type Devices interface {
	Verified(id types.PeerID) (identity.Entry, bool, error)
	Blocked(id types.PeerID) (bool, error)
}

// CertRequester fetches and verifies a missing device certificate.
type CertRequester interface {
	RequestCert(ctx context.Context, id types.PeerID, account types.GhostID) (identity.Entry, error)
}

// Service serves msglog requests for the local account.
type Service struct {
	load    Loader
	devices Devices
	certs   CertRequester
	account types.GhostID
}

// New returns a msglog sync service.
func New(
	load Loader,
	devices Devices,
	certs CertRequester,
	account types.GhostID,
) (*Service, error) {
	switch {
	case load == nil:
		return nil, errors.New("msglog loader is nil")
	case devices == nil:
		return nil, errors.New("device registry is nil")
	case certs == nil:
		return nil, errors.New("certificate requester is nil")
	case account == "":
		return nil, errors.New("local account is empty")
	}
	return &Service{load: load, devices: devices, certs: certs, account: account}, nil
}

// Response validates a request, authorizes the remote and loads one batch.
func (s *Service) Response(
	ctx context.Context,
	remote types.PeerID,
	request *protocol.SyncMessagesRequest,
) (*protocol.SyncMessagesResponse, error) {
	if request == nil {
		return nil, errors.New("sync request is nil")
	}
	chat := types.GhostID(request.GetChatId())
	if chat == "" {
		return nil, errors.New("sync chat is empty")
	}
	if _, err := s.authorize(ctx, remote, chat); err != nil {
		return nil, err
	}

	seen, err := parseSeen(request.GetSeen())
	if err != nil {
		return nil, err
	}
	have, err := parseHave(request.GetHave())
	if err != nil {
		return nil, err
	}

	events, err := s.load(chat, seen, have, int(request.GetLimit()))
	if err != nil {
		return nil, fmt.Errorf("failed to load msglog events: %w", err)
	}
	events, err = fitEvents(events)
	if err != nil {
		return nil, err
	}
	logger.Success("sync messages incoming request", "from", remote, "chat", chat, "sent", len(events))
	return &protocol.SyncMessagesResponse{Events: events}, nil
}

// fitEvents trims the page so the response frame stays within MaxMessageSize.
// Every event is a length-delimited field of SyncMessagesResponse, so its wire
// contribution is the field tag, the event length and the event itself.
func fitEvents(events []*protocol.GhostMessagesLog) ([]*protocol.GhostMessagesLog, error) {
	size := 0
	tagSize := protowire.SizeTag(1)
	for i, event := range events {
		size += tagSize + protowire.SizeBytes(proto.Size(event))
		if size > protocol.MaxMessageSize {
			if i == 0 {
				return nil, fmt.Errorf("failed to fit msglog event into sync frame: %d bytes", size)
			}
			return events[:i], nil
		}
	}
	return events, nil
}

func (s *Service) authorize(
	ctx context.Context,
	remote types.PeerID,
	chat types.GhostID,
) (identity.Entry, error) {
	a, b, ok := domain.DirectChatAccounts(chat)
	if !ok {
		return identity.Entry{}, ErrUnauthorized
	}
	if s.account != a && s.account != b {
		return identity.Entry{}, ErrUnauthorized
	}

	entry, ok, err := s.devices.Verified(remote)
	if err != nil {
		return identity.Entry{}, err
	}
	if !ok {
		remoteAccount := a
		if remoteAccount == s.account {
			remoteAccount = b
		}
		entry, err = s.certs.RequestCert(ctx, remote, remoteAccount)
		if err != nil {
			return identity.Entry{}, ErrUnauthorized
		}
	}
	if entry.AccountID != a && entry.AccountID != b {
		return identity.Entry{}, ErrUnauthorized
	}
	return entry, nil
}
