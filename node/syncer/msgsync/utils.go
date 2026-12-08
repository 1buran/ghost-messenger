package msgsync

import (
	"errors"
	"sort"

	"github.com/1buran/ghost-messenger/protocol"
	storemsglog "github.com/1buran/ghost-messenger/storage/msglog"
	"github.com/1buran/ghost-messenger/types"
)

func parseSeen(cursors []*protocol.OriginCursor) (map[storemsglog.OriginKey]uint64, error) {
	seen := make(map[storemsglog.OriginKey]uint64, len(cursors))
	for _, cursor := range cursors {
		origin, seq, err := parseCursor(cursor)
		if err != nil {
			return nil, err
		}
		if seq > seen[origin] {
			seen[origin] = seq
		}
	}
	return seen, nil
}

func parseHave(cursors []*protocol.OriginCursor) (storemsglog.HaveSet, error) {
	have := make(storemsglog.HaveSet)
	for _, cursor := range cursors {
		origin, seq, err := parseCursor(cursor)
		if err != nil {
			return nil, err
		}
		if have[origin] == nil {
			have[origin] = make(map[uint64]struct{})
		}
		have[origin][seq] = struct{}{}
	}
	return have, nil
}

func parseCursor(cursor *protocol.OriginCursor) (storemsglog.OriginKey, uint64, error) {
	if cursor == nil ||
		cursor.GetAccountId() == "" ||
		cursor.GetDeviceId() == "" ||
		cursor.GetGen() == 0 ||
		cursor.GetSeq() == 0 {
		return storemsglog.OriginKey{}, 0, errors.New("sync origin cursor is invalid")
	}
	return storemsglog.OriginKey{
		Account: types.GhostID(cursor.GetAccountId()),
		Device:  types.PeerID(cursor.GetDeviceId()),
		Gen:     cursor.GetGen(),
	}, cursor.GetSeq(), nil
}

func seenCursors(seen map[storemsglog.OriginKey]uint64) []*protocol.OriginCursor {
	cursors := make([]*protocol.OriginCursor, 0, len(seen))
	for origin, seq := range seen {
		cursors = append(cursors, cursor(origin, seq))
	}
	sortCursors(cursors)
	return cursors
}

func haveCursors(have storemsglog.HaveSet) []*protocol.OriginCursor {
	cursors := make([]*protocol.OriginCursor, 0)
	for origin, seqs := range have {
		for seq := range seqs {
			cursors = append(cursors, cursor(origin, seq))
		}
	}
	sortCursors(cursors)
	return cursors
}

func cursor(origin storemsglog.OriginKey, seq uint64) *protocol.OriginCursor {
	return &protocol.OriginCursor{
		AccountId: string(origin.Account),
		DeviceId:  string(origin.Device),
		Gen:       origin.Gen,
		Seq:       seq,
	}
}

func sortCursors(cursors []*protocol.OriginCursor) {
	sort.Slice(cursors, func(i, j int) bool {
		a, b := cursors[i], cursors[j]
		if a.GetAccountId() != b.GetAccountId() {
			return a.GetAccountId() < b.GetAccountId()
		}
		if a.GetDeviceId() != b.GetDeviceId() {
			return a.GetDeviceId() < b.GetDeviceId()
		}
		if a.GetGen() != b.GetGen() {
			return a.GetGen() < b.GetGen()
		}
		return a.GetSeq() < b.GetSeq()
	})
}
