package core

import (
	"testing"
	"time"
)

func TestTimerReactsOnlyToItsOwnLabel(t *testing.T) {
	t.Parallel()
	timer := NewTimer("every15s", time.Second)

	if eff := timer.Update("not a timer"); eff != nil {
		t.Fatal("❌ expected no effect for non-timer messages")
	}
	if eff := timer.Update(NewTimer("other", time.Second)); eff != nil {
		t.Fatal("❌ expected no effect for timers with another label")
	}
	if eff := timer.Update(timer); eff == nil {
		t.Fatal("❌ expected an effect for its own label")
	}
}
