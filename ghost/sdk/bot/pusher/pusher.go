package pusher

import (
	"bytes"
	"errors"
	"fmt"
	"log"
	"time"

	"github.com/dgraph-io/badger/v4"

	"github.com/1buran/ghost-messenger/ghost/storage/dbutil"
	"github.com/1buran/ghost-messenger/ghost/types"
)

const (
	pushPrefix = "push:" // user pushes
	readPrefix = "read:" // user reads
)

type Repository interface {
	Database() *badger.DB
}

type Service struct {
	repo Repository
}

func NewService(repo Repository) *Service { return &Service{repo: repo} }

func (s *Service) TrackPush(msgID, eventID string, user types.GhostID) error {
	key := pushPrefix + msgID
	val := eventID + ":" + string(user)
	log.Printf("track push, key: %s, val: %q", key, val)
	return dbutil.SaveWithTTL(s.repo.Database(), key, []byte(val), 5*time.Minute)
}

func (s *Service) LastRead(user types.GhostID) ([]byte, error) {
	cursorPos, err := dbutil.Load(s.repo.Database(), readPrefix+string(user))
	if err != nil && !errors.Is(err, badger.ErrKeyNotFound) {
		return nil, err
	}
	return cursorPos, nil
}

func (s *Service) UpdateLastRead(user types.GhostID, pos string) error {
	return dbutil.Save(s.repo.Database(), readPrefix+string(user), []byte(pos))
}

func (s *Service) AckProcessing(ackMessage string) {
	if err := s.repo.Database().Update(func(txn *badger.Txn) error {
		key := []byte(pushPrefix + ackMessage)
		item, err := txn.Get(key)
		if err != nil {
			if errors.Is(err, badger.ErrKeyNotFound) {
				return nil // this was an Ack on other message, not news push
			}
			return err
		}

		log.Printf("key found: %s", key)

		val, _ := item.ValueCopy(nil)
		parts := bytes.Split(val, []byte(":"))
		if len(parts) != 2 { // ubknown format, ignore
			return fmt.Errorf("invalid data format, want: %q, got: %s", "eventID:peerID", val)
		}

		eventID, peerID := parts[0], parts[1]
		k := append([]byte(readPrefix), peerID...)

		log.Printf("update read cursor position: set %s = %s", k, eventID)
		if err := txn.Set(k, eventID); err != nil {
			return err
		}
		log.Printf("delete key: %s", key)
		txn.Delete(key)
		return nil
	}); err != nil {
		log.Printf("error: %v", err)
	}
}
