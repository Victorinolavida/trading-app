// Package memory is an in-process publish/subscribe bus. It replaces RabbitMQ
// for live updates when publishers and subscribers share a process.
package memory

import "sync"

// Bus delivers messages to the current subscribers of a topic. Messages are not
// stored: publishing without subscribers does nothing.
type Bus struct {
	mu   sync.Mutex
	subs map[string]map[*Subscription]struct{}
}

// Subscription receives the messages published to one topic.
type Subscription struct {
	bus      *Bus
	topic    string
	messages chan []byte
}

func NewBus() *Bus {
	return &Bus{subs: make(map[string]map[*Subscription]struct{})}
}

// Subscribe starts receiving messages. Up to buffer messages wait for a slow
// reader; after that the oldest ones are dropped, so the reader always gets the
// latest message and never blocks publishers. Callers must Close it.
func (b *Bus) Subscribe(topic string, buffer int) *Subscription {
	s := &Subscription{bus: b, topic: topic, messages: make(chan []byte, max(buffer, 1))}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.subs[topic] == nil {
		b.subs[topic] = make(map[*Subscription]struct{})
	}
	b.subs[topic][s] = struct{}{}
	return s
}

// Publish delivers body to the topic's subscribers, which must not modify it.
func (b *Bus) Publish(topic string, body []byte) {
	b.mu.Lock()
	defer b.mu.Unlock()
	for s := range b.subs[topic] {
		for sent := false; !sent; {
			select {
			case s.messages <- body:
				sent = true
			default:
				select {
				case <-s.messages:
				default:
				}
			}
		}
	}
}

// Messages is never closed: readers also have to watch their own context.
func (s *Subscription) Messages() <-chan []byte { return s.messages }

// Close stops the delivery. It can be called more than once.
func (s *Subscription) Close() {
	s.bus.mu.Lock()
	defer s.bus.mu.Unlock()
	delete(s.bus.subs[s.topic], s)
	if len(s.bus.subs[s.topic]) == 0 {
		delete(s.bus.subs, s.topic)
	}
}
