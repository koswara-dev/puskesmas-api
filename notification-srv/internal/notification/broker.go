package notification

import (
	"sync"
	"time"
)

// Event represents a real-time clinical notification broadcast via SSE.
type Event struct {
	EventType     string    `json:"event_type"`
	TenantID      string    `json:"tenant_id"`
	VisitID       string    `json:"visit_id,omitempty"`
	QueueCode     string    `json:"queue_code,omitempty"`
	Message       string    `json:"message"`
	ActorRole     string    `json:"actor_role,omitempty"`
	CorrelationID string    `json:"correlation_id,omitempty"`
	Timestamp     time.Time `json:"timestamp"`
}

// Broker manages tenant-isolated SSE subscriber channels safely across goroutines.
type Broker struct {
	mu          sync.RWMutex
	subscribers map[string]map[chan Event]struct{}
}

// NewBroker creates a new multi-tenant SSE Broker.
func NewBroker() *Broker {
	return &Broker{
		subscribers: make(map[string]map[chan Event]struct{}),
	}
}

// Subscribe registers a buffered channel for the given tenantID.
func (b *Broker) Subscribe(tenantID string) chan Event {
	ch := make(chan Event, 16)
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.subscribers[tenantID] == nil {
		b.subscribers[tenantID] = make(map[chan Event]struct{})
	}
	b.subscribers[tenantID][ch] = struct{}{}
	return ch
}

// Unsubscribe removes the channel and closes it.
func (b *Broker) Unsubscribe(tenantID string, ch chan Event) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if subs, ok := b.subscribers[tenantID]; ok {
		if _, exists := subs[ch]; exists {
			delete(subs, ch)
			close(ch)
		}
		if len(subs) == 0 {
			delete(b.subscribers, tenantID)
		}
	}
}

// Publish broadcasts an event only to subscribers of ev.TenantID without blocking slow consumers.
func (b *Broker) Publish(ev Event) int {
	if ev.Timestamp.IsZero() {
		ev.Timestamp = time.Now()
	}

	b.mu.RLock()
	defer b.mu.RUnlock()

	subs := b.subscribers[ev.TenantID]
	delivered := 0
	for ch := range subs {
		select {
		case ch <- ev:
			delivered++
		default:
		}
	}
	return delivered
}
