package transfer

import "encoding/hex"

// Cursor stores the last acknowledged byte offset of a transfer.
type Cursor interface {
	Load(key string) (int64, bool, error)
	Save(key string, offset int64) error
}

// Key returns the cursor key of a transfer.
func Key(peerKey string, sha []byte) string {
	return "transfer:" + peerKey + ":" + hex.EncodeToString(sha)
}

func loadCursor(cursor Cursor, key string) int64 {
	off, ok, err := cursor.Load(key)
	if err != nil {
		logger.Warn("failed to load transfer cursor", "key", key, "error", err)
		return 0
	}
	if !ok {
		return 0
	}
	return off
}

func saveCursor(cursor Cursor, key string, off int64) {
	if err := cursor.Save(key, off); err != nil {
		logger.Warn("failed to save transfer cursor", "key", key, "error", err)
	}
}
