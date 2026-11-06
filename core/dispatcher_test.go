package core

import (
	"testing"
	"time"
)

type testMsg struct{}

type replyMsg struct{ text string }

// countingModel counts how many testMsg events it received.
type countingModel struct {
	count int
}

func (m *countingModel) Update(msg Msg) Effect {
	if _, ok := msg.(testMsg); ok {
		m.count++
	}
	return nil
}

// echoModel reacts to testMsg with an effect whose result comes back as
// replyMsg, signaling done when the result was delivered.
type echoModel struct {
	done chan string
}

func (m *echoModel) Update(msg Msg) Effect {
	switch msg := msg.(type) {
	case testMsg:
		return func() Msg { return replyMsg{text: "reply"} }
	case replyMsg:
		m.done <- msg.text
	}
	return nil
}

// signalModel signals when it receives a testMsg.
type signalModel struct {
	done chan struct{}
}

func (m *signalModel) Update(msg Msg) Effect {
	if _, ok := msg.(testMsg); ok {
		m.done <- struct{}{}
	}
	return nil
}

// panickingModel panics on every testMsg.
type panickingModel struct{}

func (m *panickingModel) Update(msg Msg) Effect {
	if _, ok := msg.(testMsg); ok {
		panic("boom")
	}
	return nil
}

func TestDispatcherDeliversToAllModelsAndRunsEffects(t *testing.T) {
	t.Parallel()
	ctx := t.Context()

	counter := &countingModel{}
	echo := &echoModel{done: make(chan string, 1)}

	d := NewDispatcher()
	d.RegisterConsumer(counter)
	d.RegisterConsumer(echo)

	go d.Run(ctx)

	d.Dispatch(testMsg{})

	select {
	case got := <-echo.done:
		if got != "reply" {
			t.Fatalf("❌ effect result = %q, want %q", got, "reply")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("❌ timed out waiting for the effect result")
	}

	if counter.count != 1 {
		t.Fatalf("❌ counter = %d, want 1", counter.count)
	}
}

func TestDispatcherIgnoresNilMessages(t *testing.T) {
	t.Parallel()
	ctx := t.Context()

	signal := &signalModel{done: make(chan struct{}, 1)}
	d := NewDispatcher()
	d.RegisterConsumer(signal)

	go d.Run(ctx)

	d.Dispatch(nil)
	d.Dispatch(testMsg{})

	select {
	case <-signal.done:
		// nil was skipped without panic, testMsg was delivered
	case <-time.After(2 * time.Second):
		t.Fatal("❌ timed out waiting for testMsg delivery")
	}
}

func TestDispatcherRecoversFromModelPanic(t *testing.T) {
	t.Parallel()
	ctx := t.Context()

	signal := &signalModel{done: make(chan struct{}, 1)}
	d := NewDispatcher()
	d.RegisterConsumer(&panickingModel{})
	d.RegisterConsumer(signal)

	go d.Run(ctx)

	d.Dispatch(testMsg{})

	select {
	case <-signal.done:
		// the panicking model was recovered and the next model still ran
	case <-time.After(2 * time.Second):
		t.Fatal("❌ timed out waiting for testMsg delivery after panic")
	}
}
