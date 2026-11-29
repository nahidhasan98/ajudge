// Package live fans events out to subscribers (open browser tabs) by topic,
// e.g. "user:7" or "contest:3".
package live

import "sync"

// Hub is an in-memory publish/subscribe hub. Publish never blocks: a
// subscriber whose buffer is full misses that event (the browser re-fetches
// on reconnect, so nothing is lost permanently).
type Hub[T any] struct {
	mu     sync.RWMutex
	topics map[string]map[chan T]struct{}
	buffer int
}

// NewHub creates a hub whose subscriber channels hold buffer events.
func NewHub[T any](buffer int) *Hub[T] {
	return &Hub[T]{topics: map[string]map[chan T]struct{}{}, buffer: buffer}
}

// Subscribe returns a channel of events for topic and a function that
// unsubscribes and closes the channel. Call it exactly once.
func (h *Hub[T]) Subscribe(topic string) (<-chan T, func()) {
	ch := make(chan T, h.buffer)
	h.mu.Lock()
	if h.topics[topic] == nil {
		h.topics[topic] = map[chan T]struct{}{}
	}
	h.topics[topic][ch] = struct{}{}
	h.mu.Unlock()

	var once sync.Once
	return ch, func() {
		once.Do(func() {
			h.mu.Lock()
			delete(h.topics[topic], ch)
			if len(h.topics[topic]) == 0 {
				delete(h.topics, topic)
			}
			h.mu.Unlock()
			close(ch)
		})
	}
}

// Publish sends ev to every subscriber of each topic.
func (h *Hub[T]) Publish(ev T, topics ...string) {
	h.mu.RLock()
	defer h.mu.RUnlock()
	for _, t := range topics {
		for ch := range h.topics[t] {
			select {
			case ch <- ev:
			default: // slow subscriber; drop rather than block the publisher
			}
		}
	}
}

// Subscribers counts subscribers of a topic (for tests and metrics).
func (h *Hub[T]) Subscribers(topic string) int {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return len(h.topics[topic])
}
