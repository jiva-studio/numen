package upload

import (
	"context"
	"fmt"
	"slices"

	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/transfer"
)

// One stream to the bucket is bound by the round trip, so the parts go several at a time: at most maxPartsInFlight of
// them and at most maxBytesInFlight of memory.
const (
	maxPartsInFlight = 4
	maxBytesInFlight = 64 << 20
)

// flight sends the parts of an upload several at a time. It reads and hashes them in order and keeps the parts up to
// the first one not yet sent, with the states of the hashes of their stored and plain bytes, so a later run goes on
// from there. A part the server already holds is read for the hashes and not sent again. After a failure it starts no
// part and waits for the parts on their way, so the parts the server took are kept.
type flight struct {
	limit    int
	results  chan sentPart
	buffers  [][]byte
	states   map[int]partState
	finished map[int]bool
	running  int
	failure  error
}

type sentPart struct {
	number int
	buffer []byte
	err    error
}

func newFlight(s *session) *flight {
	limit := int(max(1, min(maxPartsInFlight, maxBytesInFlight/max(s.up.PartSize, 1))))
	return &flight{
		limit: limit, results: make(chan sentPart, limit), buffers: nil, states: map[int]partState{}, finished: map[int]bool{}, running: 0, failure: nil,
	}
}

func (f *flight) send(ctx context.Context, r *run, s *session) error {
	for number := s.entry.PartsDone + 1; number <= s.up.PartCount && f.failure == nil; number++ {
		if f.running == f.limit {
			f.receive(ctx, r, s)
		}
		if f.failure == nil {
			f.start(ctx, r, s, number)
		}
	}
	for f.running > 0 {
		f.receive(ctx, r, s)
	}
	return f.failure
}

func (f *flight) start(ctx context.Context, r *run, s *session, number int) {
	part, err := s.readPart(number, f.takeBuffer(s.up.PartSize)[:s.getPartLength(number)])
	if err != nil {
		f.fail(err)
		return
	}
	stored, err := s.hasher.Save()
	if err != nil {
		f.fail(fmt.Errorf("keep the hash of the stored bytes: %w", err))
		return
	}
	plain, err := s.plain.save()
	if err != nil {
		f.fail(err)
		return
	}
	f.states[number] = partState{stored: stored, plain: plain}
	if slices.Contains(s.up.Done, number) {
		f.buffers = append(f.buffers, part)
		f.finish(ctx, r, s, number, int64(len(part)))
		return
	}
	f.running++
	go func() {
		f.results <- sentPart{number: number, buffer: part, err: r.deps.Uploads.PutPart(ctx, s.up, number, part)}
	}()
}

func (f *flight) takeBuffer(size int64) []byte {
	last := len(f.buffers) - 1
	if last < 0 {
		return make([]byte, size)
	}
	buffer := f.buffers[last]
	f.buffers = f.buffers[:last]
	return buffer[:cap(buffer)]
}

func (f *flight) receive(ctx context.Context, r *run, s *session) {
	answer := <-f.results
	f.running--
	f.buffers = append(f.buffers, answer.buffer)
	if answer.err != nil {
		f.fail(answer.err)
		return
	}
	f.finish(ctx, r, s, answer.number, int64(len(answer.buffer)))
}

func (f *flight) finish(ctx context.Context, r *run, s *session, number int, length int64) {
	r.deps.addSentBytes(r.in.Vault, length)
	f.finished[number] = true
	first, last := s.entry.PartsDone, s.entry.PartsDone
	for f.finished[last+1] {
		last++
		delete(f.finished, last)
	}
	if last == first {
		return
	}
	state := f.states[last]
	for gone := first + 1; gone <= last; gone++ {
		delete(f.states, gone)
	}
	if err := r.keep(ctx, s, last, state); err != nil {
		f.fail(err)
	}
}

func (f *flight) fail(err error) {
	if f.failure == nil {
		f.failure = err
	}
}

// partState is what a later run needs to go on from the end of a part: the states of the hashes of the stored and
// the plain bytes up to there.
type partState struct {
	stored []byte
	plain  transfer.PlainProgress
}
