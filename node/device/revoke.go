package device

import (
	"context"
	"errors"
	"fmt"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/libp2p/go-libp2p/core/crypto"
	"github.com/libp2p/go-libp2p/core/host"

	"github.com/1buran/ghost-messenger/identity"
	"github.com/1buran/ghost-messenger/protocol"
	"github.com/1buran/ghost-messenger/types"
)

const (
	revokeRetryInterval = 30 * time.Second
	revokeSendTimeout   = 10 * time.Second
)

// RevokeStore persists signed destroy frames until they are delivered.
type RevokeStore interface {
	QueueDeviceRevoke(id types.PeerID, frame []byte) error
	LoadDeviceRevokes(fn func(id types.PeerID, frame []byte) bool) error
	DeleteDeviceRevoke(id types.PeerID) error
}

// Revoker signs and durably delivers device revoke frames.
type Revoker struct {
	host       host.Host
	store      RevokeStore
	accountKey crypto.PrivKey
	accountID  types.GhostID
	local      types.PeerID
}

// NewRevoker returns a revoker for the account master.
func NewRevoker(
	h host.Host,
	store RevokeStore,
	accountKey crypto.PrivKey,
	accountID types.GhostID,
	local types.PeerID,
) (*Revoker, error) {
	switch {
	case h == nil:
		return nil, errors.New("revoke host is nil")
	case store == nil:
		return nil, errors.New("revoke store is nil")
	case accountKey == nil:
		return nil, errors.New("account key is nil")
	case accountID == "":
		return nil, errors.New("account id is empty")
	case local == "":
		return nil, errors.New("local device id is empty")
	}
	return &Revoker{
		host: h, store: store, accountKey: accountKey, accountID: accountID, local: local,
	}, nil
}

// QueueRevoke signs a destroy frame, stores it durably and tries to deliver it
// immediately. A failed immediate attempt is retried by Start.
func (r *Revoker) QueueRevoke(target types.PeerID, recipients []types.PeerID) error {
	if target == "" {
		return errors.New("revoke target is empty")
	}
	body := &protocol.GhostDeviceRevoke{
		AccountId: string(r.accountID),
		DeviceId:  string(target),
		Version:   uint64(time.Now().UnixNano()),
	}
	sign, err := identity.IssueRevoke(r.accountKey, body)
	if err != nil {
		return err
	}
	frame, err := proto.Marshal(&protocol.GhostDeviceControl{
		Type:      protocol.GhostDeviceControl_REVOKE,
		AccountId: string(r.accountID),
		Revoke:    body,
		Sign:      sign,
	})
	if err != nil {
		return fmt.Errorf("failed to marshal device revoke: %w", err)
	}
	for _, recipient := range recipients {
		if recipient == "" || recipient == r.local {
			continue
		}
		if err := r.store.QueueDeviceRevoke(recipient, frame); err != nil {
			return fmt.Errorf("failed to queue device revoke for %s: %w", recipient, err)
		}
		go r.trySend(recipient, frame)
	}
	return nil
}

// Start retries pending destroy frames until ctx is done.
func (r *Revoker) Start(ctx context.Context) {
	go func() {
		r.sendPending()
		ticker := time.NewTicker(revokeRetryInterval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				r.sendPending()
			}
		}
	}()
}

func (r *Revoker) sendPending() {
	var pending []struct {
		id    types.PeerID
		frame []byte
	}
	if err := r.store.LoadDeviceRevokes(func(id types.PeerID, frame []byte) bool {
		pending = append(pending, struct {
			id    types.PeerID
			frame []byte
		}{id: id, frame: append([]byte(nil), frame...)})
		return true
	}); err != nil {
		logger.Warn("failed to load pending device revokes", "error", err)
		return
	}
	for _, item := range pending {
		r.trySend(item.id, item.frame)
	}
}

func (r *Revoker) trySend(target types.PeerID, frame []byte) {
	remote, err := target.Decode()
	if err != nil {
		logger.Warn("failed to decode revoke target", "device", target, "error", err)
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), revokeSendTimeout)
	defer cancel()
	stream, err := r.host.NewStream(ctx, remote, protocol.DeviceControlStreamID)
	if err != nil {
		logger.Debug("device revoke is waiting for reconnect", "device", target, "error", err)
		return
	}
	_ = stream.SetDeadline(time.Now().Add(revokeSendTimeout))
	ctl := new(protocol.GhostDeviceControl)
	if err := proto.Unmarshal(frame, ctl); err != nil {
		logger.Warn("failed to decode queued device revoke", "device", target, "error", err)
		_ = stream.Close()
		return
	}
	_, err = protocol.WriteDeviceControl(stream, ctl)
	_ = stream.Close()
	if err != nil {
		logger.Debug("failed to send device revoke", "device", target, "error", err)
		return
	}
	if err := r.store.DeleteDeviceRevoke(target); err != nil {
		logger.Warn("failed to clear delivered device revoke", "device", target, "error", err)
		return
	}
	logger.Success("device revoke delivered", "device", target)
}
