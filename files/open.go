package files

import (
	"fmt"
	"os"

	"github.com/1buran/ghost-messenger/domain"
)

// Ready reports whether the final file of a transfer is stored locally.
func (r *Repo) Ready(fileID string) bool {
	if !domain.IsUUID(fileID) {
		return false
	}
	info, err := os.Stat(r.path(fileID))
	return err == nil && info.Mode().IsRegular()
}

// Open returns the original name and the completed local file of an incoming
// transfer. The caller must close the file.
func (r *Repo) Open(fileID string) (string, *os.File, error) {
	ft, err := r.stored(fileID)
	if err != nil {
		return "", nil, err
	}
	f, err := os.Open(r.path(ft.ID))
	if err != nil {
		return "", nil, fmt.Errorf("failed to open local file: %w", err)
	}
	return ft.Name, f, nil
}
