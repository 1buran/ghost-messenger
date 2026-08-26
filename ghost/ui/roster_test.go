package ui

import (
	"testing"
	"time"

	"github.com/1buran/ghost-messenger/ghost/core"
)

func TestRosterModelReactsToItsTimer(t *testing.T) {
	t.Parallel()
	model := NewRosterModel(nil, nil, nil, "me")

	if eff := model.Update("not a timer"); eff != nil {
		t.Fatal("❌ expected no effect for non-timer messages")
	}

	if eff := model.Update(core.NewTimer("other", time.Second)); eff != nil {
		t.Fatal("❌ expected no effect for timers with another label")
	}

	timer := core.NewTimer(RosterRefreshInterval, time.Second)
	if eff := model.Update(timer); eff == nil {
		t.Fatal("❌ expected an effect for the roster timer")
	}
}
