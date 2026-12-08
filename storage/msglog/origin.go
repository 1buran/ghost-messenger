package msglog

import (
	"errors"
	"fmt"

	"github.com/dgraph-io/badger/v4"
)

const originGenWidth = 8

// originRepo owns the msg:log:origin:gen key.
type originRepo struct {
	db *badger.DB
}

// originGenKey stores the local msglog generation, not a chat entry.
var originGenKey = []byte("msg:log:origin:gen")

// gen returns the generation of the local messages log. It is generated
// on first use and persisted so it survives restarts. The value is random and
// never zero; a new value means the origin sequence was recreated.
func (r originRepo) gen() (uint64, error) {
	var gen uint64
	err := r.db.Update(func(txn *badger.Txn) error {
		item, err := txn.Get(originGenKey)
		switch {
		case err == nil:
			value, err := item.ValueCopy(nil)
			if err != nil {
				return err
			}
			gen, err = decodeOriginGen(value)
			return err
		case !errors.Is(err, badger.ErrKeyNotFound):
			return err
		}

		gen, err = newOriginGen()
		if err != nil {
			return err
		}
		return txn.Set(originGenKey, encodeOriginGen(gen))
	})
	if err != nil {
		return 0, fmt.Errorf("failed to load origin generation: %w", err)
	}
	return gen, nil
}
