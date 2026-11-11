// Package presence monitors connected contacts and publishes presence changes
// to the core dispatcher.
package presence

import "github.com/1buran/ghost-messenger/types"

// Change is one contact presence transition.
type Change struct {
	Peer   types.GhostID
	Online bool
}

// Changes is the result of one presence scan.
type Changes []Change
