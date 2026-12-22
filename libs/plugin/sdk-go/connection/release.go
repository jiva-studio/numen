package connection

import (
	"context"
	"sync/atomic"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/process"
)

// Releaser tells the host that the process of the plugin has finished its work.
type Releaser = process.Releaser

type lookupKey struct{}

// lookup records whether the operation of one call is a lookup, connections.detected or an option list, and
// whether it answered.
type lookup struct {
	isLookup   bool
	isAnswered bool
}

func withLookup(ctx context.Context) (context.Context, *lookup) {
	answered := &lookup{}
	return context.WithValue(ctx, lookupKey{}, answered), answered
}

func beginLookup(ctx context.Context) {
	if answered, ok := ctx.Value(lookupKey{}).(*lookup); ok {
		answered.isLookup = true
	}
}

func markLookup(ctx context.Context) {
	if answered, ok := ctx.Value(lookupKey{}).(*lookup); ok {
		answered.isAnswered = true
	}
}

// openCalls counts the calls of a provider that have not answered, and releases the process after a
// lookup that no other call overlaps while the process has served nothing but lookups: a process that
// served another operation keeps what that operation built, such as a session, for the next one.
type openCalls struct {
	releaser Releaser
	count    atomic.Int64
	isWorked atomic.Bool
}

func (o *openCalls) begin() {
	o.count.Add(1)
}

func (o *openCalls) end(ctx context.Context, answered *lookup) {
	if !answered.isLookup {
		o.isWorked.Store(true)
	}
	isLast := o.count.Add(-1) == 0
	if !isLast || !answered.isAnswered || o.isWorked.Load() {
		return
	}
	process.ReleaseAndLog(context.WithoutCancel(ctx), o.releaser)
}
