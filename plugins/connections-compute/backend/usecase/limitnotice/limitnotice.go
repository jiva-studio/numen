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

// Service is a service of the Compute server with a limit of its own, named as a person calls it.
type Service string

const (
	// Chat is the chat with the models.
	Chat Service = "chat"
	// Search is the embedding of texts for the search.
	Search Service = "search"
	// Transcription is the transcription of recordings.
	Transcription Service = "transcription"
)

// Notice keeps the health items of the limits. The host keeps the items of a plugin stopped as idle, so the first
// answered call of a service after a start clears its item even where this process reported none.
type Notice struct {
	health ports.Health
	report ReportFault
	zone   *time.Location

	mu        sync.Mutex
	isCleared map[Service]bool
}

// ReportFault writes a failure that nothing else handles.
type ReportFault func(what string, err error)

// New returns the notice over the health items of the host, writing a failed call of the host to report and the end
// of a limit as a date and a time in zone.
func New(health ports.Health, report ReportFault, zone *time.Location) *Notice {
	return &Notice{health: health, report: report, zone: zone, mu: sync.Mutex{}, isCleared: map[Service]bool{}}
}

// Update reports the limit of the service where err is session.LimitReachedError, and clears its item where err is
// nil. Any other error changes nothing. A failed call of the host goes to the fault reporter, and a failed clear is
// sent again at the next answered call.
func (n *Notice) Update(ctx context.Context, service Service, err error) {
	n.mu.Lock()
	defer n.mu.Unlock()
	if limit, isLimit := errors.AsType[session.LimitReachedError](err); isLimit {
		item := health.Item{Key: getKey(service), Severity: health.Error, Text: getText(service, limit.Until.In(n.zone)), Detail: "", Action: nil}
		n.isCleared[service] = false
		if reportErr := n.health.Report(ctx, item); reportErr != nil {
			n.report("report the "+getKey(service)+" health item", reportErr)
		}
		return
	}
	if err != nil || n.isCleared[service] {
		return
	}
	if clearErr := n.health.Clear(ctx, getKey(service)); clearErr != nil {
		n.report("clear the "+getKey(service)+" health item", clearErr)
		return
	}
	n.isCleared[service] = true
}

func getText(service Service, until time.Time) string {
	return "Numen Compute " + string(service) + " limit reached until " + until.Format("2 January 2006, 15:04")
}

func getKey(service Service) string {
	return string(service) + "-limit"
}
