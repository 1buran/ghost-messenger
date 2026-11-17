package messages

import (
	"errors"

	msg "github.com/1buran/ghost-messenger/messages"
	"github.com/1buran/ghost-messenger/types"
)

// Search returns up to limit stored messages accepted by keep, oldest first.
// peer limits the scan to one conversation; an empty peer scans the whole feed.
// before is the cursor of the oldest match already shown, or empty to start
// from the newest match. prefilter checks raw bodies before their metadata is
// read.
func (h Repo) Search(peer types.GhostID, before []byte, limit int, prefilter func([]byte) bool, keep func(msg.Message) bool) ([]msg.Message, error) {
	if prefilter == nil {
		return nil, errors.New("message prefilter is nil")
	}
	if keep == nil {
		return nil, errors.New("message filter is nil")
	}

	prefix := bodyPrefix
	prefetchValues := true
	if peer != "" {
		prefix = peerKeyPrefix(peer)
		prefetchValues = false
	}

	return h.scan(scanOpts{
		prefix:         prefix,
		cursor:         before,
		limit:          limit,
		prefetchValues: prefetchValues,
		reverse:        true,
		prefilter:      prefilter,
		keep:           keep,
	})
}

// Around returns up to older messages before cursor, the cursor itself and up
// to newer messages after it, oldest first. peer limits the window to one
// conversation; an empty peer uses the global feed.
func (h Repo) Around(peer types.GhostID, cursor []byte, older, newer int) ([]msg.Message, error) {
	if len(cursor) == 0 {
		return nil, errors.New("message cursor is empty")
	}
	if older < 0 || newer < 0 {
		return nil, errors.New("message window size is negative")
	}

	prefix := bodyPrefix
	prefetchValues := true
	if peer != "" {
		prefix = peerKeyPrefix(peer)
		prefetchValues = false
	}

	items := make([]msg.Message, 0, older+newer+1)
	if older > 0 {
		page, err := h.scan(scanOpts{
			prefix:         prefix,
			cursor:         cursor,
			limit:          older,
			prefetchValues: prefetchValues,
			reverse:        true,
		})
		if err != nil {
			return nil, err
		}
		items = append(items, page...)
	}

	page, err := h.scan(scanOpts{
		prefix:         prefix,
		cursor:         cursor,
		limit:          newer + 1,
		prefetchValues: prefetchValues,
		reverse:        false,
		inclusive:      true,
	})
	if err != nil {
		return nil, err
	}
	return append(items, page...), nil
}
