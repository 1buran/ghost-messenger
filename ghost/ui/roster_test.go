package ui

import (
	"testing"
	"time"

	"github.com/1buran/ghost-messenger/ghost/core"
)

func TestRosterModelRequiresWakeUp(t *testing.T) {
	model := NewRosterModel(nil, nil, nil, "me")

	if eff := model.Update("not a wake-up"); eff != nil {
		t.Fatal("expected no effect for non-wake-up messages")
	}

	wakeUp := RosterMonitorWakeUp(core.NewTimer(1 * time.Second))
	if eff := model.Update(wakeUp); eff == nil {
		t.Fatal("expected an effect for RosterMonitorWakeUp")
	}
}
