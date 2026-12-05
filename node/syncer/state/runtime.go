// Package state contains the replicated state adapters used by contact sync.
package state

// RuntimeStore is the runtime key-value storage needed by state components.
type RuntimeStore interface {
	LoadRuntime(key string) ([]byte, bool, error)
	SaveRuntime(key string, value []byte) error
	UpdateRuntime(
		key string,
		fn func(old []byte, found bool) (next []byte, write bool, err error),
	) error
}
