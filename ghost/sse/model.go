package sse

import "github.com/1buran/ghost-messenger/ghost/core"

// Update implements core.Model. When the dispatcher delivers an SSEMessage
// value, the model forwards it into the shared SSE channel. The send is
// blocking on purpose: effects run in separate goroutines, so a full bus
// only slows down the effect, and no frame is silently dropped.
func (m *SSEMessage) Update(msg core.Msg) core.Effect {
	if payload, ok := msg.(SSEMessage); ok {
		return func() core.Msg {
			SSEMEssageBus <- payload
			return nil
		}
	}
	return nil
}
