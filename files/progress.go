package files

import "github.com/1buran/ghost-messenger/transfer"

// Progress reports the last acknowledged offset of an outgoing transfer. It
// returns zero when the cursor is missing.
func (r *Repo) Progress(peerKey, fileID string, sha []byte) int64 {
	off, ok, err := r.Load(transfer.Key(peerKey, fileID, sha))
	if err != nil || !ok {
		return 0
	}
	return off
}
