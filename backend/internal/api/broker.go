package api

import (
	"sync"

	"harness_custom/internal/agent"
)

// Broker fans out real-time AgentEvents to active SSE subscribers per session.
type Broker struct {
	mu   sync.RWMutex
	subs map[string]map[chan agent.AgentEvent]struct{}
}

func NewBroker() *Broker {
	return &Broker{
		subs: make(map[string]map[chan agent.AgentEvent]struct{}),
	}
}

func (b *Broker) Subscribe(sessionID string) (<-chan agent.AgentEvent, func()) {
	ch := make(chan agent.AgentEvent, 64)
	b.mu.Lock()
	if b.subs[sessionID] == nil {
		b.subs[sessionID] = make(map[chan agent.AgentEvent]struct{})
	}
	b.subs[sessionID][ch] = struct{}{}
	b.mu.Unlock()

	cancel := func() {
		b.mu.Lock()
		if m, ok := b.subs[sessionID]; ok {
			if _, exists := m[ch]; exists {
				delete(m, ch)
				close(ch)
			}
			if len(m) == 0 {
				delete(b.subs, sessionID)
			}
		}
		b.mu.Unlock()
	}
	return ch, cancel
}

func (b *Broker) Publish(sessionID string, ev agent.AgentEvent) {
	b.mu.RLock()
	m := b.subs[sessionID]
	for ch := range m {
		select {
		case ch <- ev:
		default:
			// Drop slow-consumer overflow instead of stalling the agent loop.
		}
	}
	b.mu.RUnlock()
}
