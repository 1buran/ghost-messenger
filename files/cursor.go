package files

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math"
)

// Load implements transfer.Cursor.
func (r *Repo) Load(key string) (int64, bool, error) {
	raw, ok, err := r.store.LoadRuntime(key)
	if err != nil || !ok {
		return 0, ok, err
	}
	if len(raw) != 8 {
		return 0, false, fmt.Errorf("transfer cursor %q has %d bytes, want 8", key, len(raw))
	}
	off := binary.BigEndian.Uint64(raw)
	if off > math.MaxInt64 {
		return 0, false, fmt.Errorf("transfer cursor %q is too large", key)
	}
	return int64(off), true, nil
}

// Save implements transfer.Cursor.
func (r *Repo) Save(key string, off int64) error {
	if key == "" {
		return errors.New("cursor key is empty")
	}
	if off < 0 {
		return errors.New("cursor offset is negative")
	}

	var raw [8]byte
	binary.BigEndian.PutUint64(raw[:], uint64(off))
	if err := r.store.SaveRuntime(key, raw[:]); err != nil {
		return fmt.Errorf("failed to save transfer cursor: %w", err)
	}
	return nil
}
