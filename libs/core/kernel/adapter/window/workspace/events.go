package workspace

import (
	"time"

	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapterlib/broadcast"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/tablinks"
)

// maxPendingEvents is the queue size of one watch.
const maxPendingEvents = 1024

// NewLinkEvents is the broadcast of the tab link events of one window.
func NewLinkEvents() *broadcast.Broadcaster[tablinks.Event] {
	return &broadcast.Broadcaster[tablinks.Event]{
		IsLatest:  true,
		IsOrdered: true,
		GetTopic:  getEventTopic,
		// A subscriber queues at most one snapshot and one sync per group, so
		// no event is dropped below this many groups.
		Capacity: maxPendingEvents,
	}
}

// ScheduleAfter runs f once after d and returns the function that cancels it, which reports whether f had not yet started.
func ScheduleAfter(d time.Duration, f func()) func() bool { return time.AfterFunc(d, f).Stop }

func getEventTopic(e tablinks.Event) string {
	switch {
	case e.Sync != nil:
		return "sync:" + e.Sync.GroupID
	case e.Move != nil:
		return "move:" + e.Move.Tab.ID
	case e.Highlight != nil:
		return "highlight:" + e.Highlight.WindowID
	default:
		return "snapshot"
	}
}
