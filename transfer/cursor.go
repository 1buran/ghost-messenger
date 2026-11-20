package transfer

import "encoding/hex"

// Key returns the cursor key of a transfer. A transfer without a whole-file
// SHA is keyed by its FILE message ID.
func Key(peerKey, id string, sha []byte) string {
	if len(sha) == 0 {
		return "transfer:" + peerKey + ":" + id
	}
	return "transfer:" + peerKey + ":" + hex.EncodeToString(sha)
}

func loadCursor(repo Repo, key string) int64 {
	off, ok, err := repo.Load(key)
	if err != nil {
		logger.Warn("failed to load transfer cursor", "key", key, "error", err)
		return 0
	}
	if !ok {
		return 0
	}
	return off
}

func saveCursor(repo Repo, key string, off int64) {
	if err := repo.Save(key, off); err != nil {
		logger.Warn("failed to save transfer cursor", "key", key, "error", err)
	}
}
