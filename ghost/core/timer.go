package core

import "time"

// Timer is a reusable wake-up message: an Update handler receiving it can
// return an effect that waits for the next tick and returns the same Timer
// back to the loop. Register Timer itself as a model for a standalone
// periodic trigger, or alias it into a dedicated message type so models can
// tell different timers apart.
type Timer struct {
	Tick <-chan time.Time
}

// NewTimer returns a Timer that ticks every interval.
func NewTimer(interval time.Duration) Timer {
	return Timer{Tick: time.Tick(interval)}
}

// Update implements Model for the standalone timer.
func (t Timer) Update(msg Msg) Effect {
	if _, ok := msg.(Timer); !ok {
		return nil
	}
	return func() Msg {
		<-t.Tick
		return t
	}
}
