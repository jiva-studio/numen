package embedchunks

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/searchsource"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/vaultreading"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/vector"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

// noKeptVectors holds no vector and takes none.
type noKeptVectors struct{}

func (noKeptVectors) SaveVectors(context.Context, []vector.StoredVector) error { return nil }

func (noKeptVectors) GetKeptVectors(context.Context, string, [][]byte) (map[string][]byte, error) {
	return nil, nil
}

// A batch whose send is canceled leaves the reports: they name only a source still in flight,
// and none when an earlier batch finished while the send waited.
func TestACanceledSendWithdrawsItsBatchFromTheReport(t *testing.T) {
	t.Parallel()
	const (
		inFlight = "library/in-flight.epub"
		finished = "library/finished.epub"
		unsent   = "library/a.epub"
	)
	var last vaultreading.EmbedResult
	send := newProducer(Embed{vectors: noKeptVectors{}}, nil)
	target := batchTarget{model: searchsource.Description{Name: "m", Width: 32}}
	res := &vaultreading.EmbedResult{}
	track := newTracker(func(r vaultreading.EmbedResult) { last = r }, 1, res, &sync.Mutex{})
	activeID := track.enter([]string{inFlight})
	track.publish(func(*vaultreading.EmbedResult) {})
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	err := send.sendBatches(ctx, target,
		[]domain.SearchResult{{Path: unsent}}, []string{"a passage of the book"}, track, make(chan preparedBatch))

	if !errors.Is(err, context.Canceled) {
		t.Fatalf("the send ended with %v, want context.Canceled", err)
	}
	if last.CurrentSource != inFlight || !slices.Equal(last.Active, []string{inFlight}) {
		t.Errorf("the last report names %q with %v in flight, want %q alone", last.CurrentSource, last.Active, inFlight)
	}
	track.leave(activeID)

	res.CurrentSource = finished
	err = send.sendBatches(ctx, target,
		[]domain.SearchResult{{Path: unsent}}, []string{"a passage of the book"}, track, make(chan preparedBatch))
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("the send ended with %v, want context.Canceled", err)
	}
	if last.CurrentSource != "" || len(last.Active) != 0 {
		t.Errorf("the last report names %q with %v in flight, want no source after the earlier batch finished", last.CurrentSource, last.Active)
	}
	if !track.isIdle() {
		t.Error("the unsent batch is still listed as in flight")
	}
}
