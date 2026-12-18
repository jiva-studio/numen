// Package limitnotice keeps a health item of the plugin for each service of the Compute server that refuses calls
// over a limit of the account: reported when the server answers that the limit is reached, cleared after the next
// call of that service the server answers.
package limitnotice

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/health"
	"github.com/jiva-studio/numen/plugins/connections-compute/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/connections-compute/backend/ports"
)

// Service is a service of the Compute server with a limit of its own.
type Service struct {
	// key is the key of its health item.
	key string
	// name is what a person calls it.
	name string
}

var (
	// Chat is the chat with the models.
	Chat = Service{key: "chat-limit", name: "chat"}
	// Search is the embedding of texts for the search.
	Search = Service{key: "search-limit", name: "search"}
)

// Notice keeps the health items of the limits.
type Notice struct {
	health ports.Health

	mu sync.Mutex
	// isCleared holds the services whose item this process cleared. The host keeps the items of a plugin stopped
	// as idle, so the first answered call after a start clears the item of its service.
	isCleared map[Service]bool
}

// New returns the notice over the health items of the host.
func New(health ports.Health) *Notice {
	return &Notice{health: health, mu: sync.Mutex{}, isCleared: map[Service]bool{}}
}

// Note reports the limit of the service where err is session.LimitReachedError, and clears its item where err is
// nil. Any other error changes nothing. A report the host does not take is sent again at the next call.
func (n *Notice) Note(ctx context.Context, service Service, err error) {
	n.mu.Lock()
	defer n.mu.Unlock()
	if limit, isLimit := errors.AsType[session.LimitReachedError](err); isLimit {
		item := health.Item{Key: service.key, Severity: health.Error, Text: getText(service, limit.Until), Detail: "", Action: nil}
		if n.health.Report(ctx, item) == nil {
			n.isCleared[service] = false
		}
		return
	}
	if err != nil || n.isCleared[service] {
		return
	}
	if n.health.Clear(ctx, service.key) == nil {
		n.isCleared[service] = true
	}
}

func getText(service Service, until time.Time) string {
	return "Numen Compute " + service.name + " limit reached until " + until.UTC().Format("2 January 2006")
}
