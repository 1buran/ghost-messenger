// Package core contains the in-process message dispatcher used to wire
// producers (network, HTTP, timers) to consumer models (actors). It is
// transport-agnostic and must not import infrastructure packages.
package core

import (
	"context"
	"fmt"
	"log/slog"
)

// component identifies the core package in structured logs.
const component = "core"

// logger is the package logger, scoped with the component attribute. It is
// built once instead of on every call, which would clone the handler each time.
var logger = slog.Default().With("component", component)

// Msg is an event delivered to every registered model.
type Msg any

// Effect is a delayed side effect. It may return a Msg that is delivered
// back to the dispatcher loop, or nil for fire-and-forget effects.
//
// Effects run in their own goroutine, so they must not mutate model state;
// they should only use the dependencies captured by the closure and report
// the result back as a Msg when someone needs to react to it.
type Effect func() Msg

// Model is a consumer (actor) registered in a Dispatcher. Update is called
// sequentially from the dispatcher loop for every incoming Msg.
//
// Update must be a pure state transition: mutate the model state only and
// return an Effect for any I/O (network, storage, timers, rendering). It
// must never call Dispatcher.Send synchronously, otherwise recursive event
// loops are possible.
type Model interface {
	Update(msg Msg) Effect
}

// Dispatcher delivers every incoming message to all registered models in a
// single loop over a single input channel. Effect results are sent back to
// the same channel and processed in the next iterations.
type Dispatcher struct {
	msgs   chan Msg
	models []Model
}

// NewDispatcher returns a Dispatcher with a buffered input channel.
func NewDispatcher() *Dispatcher {
	return &Dispatcher{msgs: make(chan Msg, 256)}
}

// RegisterConsumer registers a model. Call it before Run starts; the models
// slice is only read from the dispatcher loop afterwards, so no locking is
// needed as long as registration happens up front.
func (d *Dispatcher) RegisterConsumer(m Model) {
	d.models = append(d.models, m)
}

// Send delivers msg to the dispatcher loop. It is safe for concurrent use
// and never blocks: if the input buffer is full the message is dropped.
func (d *Dispatcher) Send(msg Msg) {
	select {
	case d.msgs <- msg:
	default:
	}
}

// Run starts the dispatcher loop and blocks until ctx is done.
func (d *Dispatcher) Run(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case msg := <-d.msgs:
			if msg == nil {
				continue
			}
			for _, m := range d.models {
				eff := d.updateModel(m, msg)
				if eff == nil {
					continue
				}
				go func() {
					if result := eff(); result != nil {
						d.Send(result)
					}
				}()
			}
		}
	}
}

// updateModel calls m.Update and recovers from model panics so a broken
// model cannot stop the whole dispatcher loop.
func (d *Dispatcher) updateModel(m Model, msg Msg) (eff Effect) {
	defer func() {
		if r := recover(); r != nil {
			logger.Error("model panic", "model", fmt.Sprintf("%T", m), "panic", r)
		}
	}()
	return m.Update(msg)
}
