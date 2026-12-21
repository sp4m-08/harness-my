package model

import (
	"context"
	"sync"
)

// FakeTurn describes a scripted response for one StreamChat call in tests.
type FakeTurn struct {
	Events []StreamEvent
	Err    error
}

// FakeProvider returns scripted turns sequentially for deterministic unit tests.
type FakeProvider struct {
	mu       sync.Mutex
	Turns    []FakeTurn
	Requests []ChatRequest
	idx      int
}

func (f *FakeProvider) Name() string {
	return "fake"
}

func (f *FakeProvider) StreamChat(ctx context.Context, _ string, req ChatRequest) (<-chan StreamEvent, error) {
	f.mu.Lock()
	f.Requests = append(f.Requests, req)
	var turn FakeTurn
	if f.idx < len(f.Turns) {
		turn = f.Turns[f.idx]
		f.idx++
	} else {
		turn = FakeTurn{
			Events: []StreamEvent{
				{Type: EventTextDelta, TextDelta: "done"},
				{Type: EventDone, StopReason: "stop"},
			},
		}
	}
	f.mu.Unlock()

	if turn.Err != nil {
		return nil, turn.Err
	}

	ch := make(chan StreamEvent, len(turn.Events)+1)
	go func() {
		defer close(ch)
		for _, ev := range turn.Events {
			select {
			case <-ctx.Done():
				ch <- StreamEvent{Type: EventError, Err: ctx.Err()}
				return
			case ch <- ev:
			}
		}
	}()
	return ch, nil
}
