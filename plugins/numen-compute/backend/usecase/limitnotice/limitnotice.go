// Package limitnotice keeps the health item of the plugin for the limit the services of the Compute server share:
// reported when the server refuses a call over the limit, cleared after the next call the server answers.
package limitnotice

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/health"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/ports"
)

// key is the key of the health item of the limit.
const key = "limit"

// Notice keeps the health item of the limit. The host keeps the items of a plugin stopped as idle, so the first
// answered call after a start clears the item even where this process reported none.
type Notice struct {
	health ports.Health
	report ReportFault
	zone   *time.Location

	mu        sync.Mutex
	isCleared bool
}

// ReportFault writes a failure that nothing else handles.
type ReportFault func(what string, err error)

// New returns the notice over the health items of the host, writing a failed call of the host to report and the end
// of the limit as a date in zone.
func New(health ports.Health, report ReportFault, zone *time.Location) *Notice {
	return &Notice{health: health, report: report, zone: zone, mu: sync.Mutex{}, isCleared: false}
}

// Update reports the limit where err is session.LimitReachedError, and clears its item where err is nil. Any other
// error changes nothing. A failed call of the host goes to the fault reporter, and a failed clear is sent again at the
// next answered call.
func (n *Notice) Update(ctx context.Context, err error) {
	n.mu.Lock()
	defer n.mu.Unlock()
	if limit, isLimit := errors.AsType[session.LimitReachedError](err); isLimit {
		item := health.Item{Key: key, Severity: health.Error, Text: n.getText(limit), Detail: "", Action: nil}
		n.isCleared = false
		if reportErr := n.health.Report(ctx, item); reportErr != nil {
			n.report("report the "+key+" health item", reportErr)
		}
		return
	}
	if err != nil || n.isCleared {
		return
	}
	if clearErr := n.health.Clear(ctx, key); clearErr != nil {
		n.report("clear the "+key+" health item", clearErr)
		return
	}
	n.isCleared = true
}

func (n *Notice) getText(limit session.LimitReachedError) string {
	until := limit.Until.In(n.zone).Format("2 January 2006")
	if limit.IsFreeUsePaused {
		return "Free use is paused until " + until
	}
	return "Monthly limit reached until " + until
}
