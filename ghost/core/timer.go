package core

import "time"

// Timer is a periodic wake-up message. A Timer registered as a model reacts
// only to Timer messages with the same Label, waits for the next tick, and
// sends itself back to the loop. Other models filter by Label too.
type Timer struct {
	Label string
	tick  <-chan time.Time
}

// NewTimer returns a Timer with the given label that ticks every interval.
func NewTimer(label string, interval time.Duration) Timer {
	return Timer{Label: label, tick: time.Tick(interval)}
}

// Update implements Model for the timer itself.
func (t Timer) Update(msg Msg) Effect {
	m, ok := msg.(Timer)
	if !ok || m.Label != t.Label {
		return nil
	}
	return func() Msg {
		<-t.tick
		return t
	}
}
