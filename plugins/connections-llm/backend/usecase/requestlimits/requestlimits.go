// Package requestlimits keeps the request timeout of the settings and the models that have answered,
// and tells how long a request to a service may take.
package requestlimits

import (
	"sync"
	"time"

	"github.com/jiva-studio/numen/plugins/connections-llm/backend/domain/limits"
)

// Limits holds the request timeout of the settings and the models that have answered. The zero value is
// ready.
type Limits struct {
	mu      sync.Mutex
	timeout time.Duration
	served  map[string]struct{}
}

// Configure reads the settings of the plugin. A request timeout that is not a positive number in
// seconds leaves the default of the operation.
func (l *Limits) Configure(values map[string]string) {
	timeout := limits.ParseTimeout(values)
	l.mu.Lock()
	defer l.mu.Unlock()
	l.timeout = timeout
}

// Get returns how long a request of the operation to the model of the type at the address may take.
func (l *Limits) Get(typeID, address, model, op string) time.Duration {
	l.mu.Lock()
	defer l.mu.Unlock()
	_, isServed := l.served[limits.GetServedKey(address, model)]
	return limits.GetLimit(l.timeout, typeID, op, isServed)
}

// MarkServed records that the model at the address has answered, which ends its long first limit.
func (l *Limits) MarkServed(address, model string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.served == nil {
		l.served = map[string]struct{}{}
	}
	l.served[limits.GetServedKey(address, model)] = struct{}{}
}
