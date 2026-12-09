package upload

import (
	"context"
	"fmt"
	"slices"
)

// One stream to the bucket is bound by the round trip, so the parts go several at a time: at most maxPartsInFlight of
// them and at most maxBytesInFlight of memory.
const (
	maxPartsInFlight = 4
	maxBytesInFlight = 64 << 20
)

// flight sends the parts of an upload several at a time. It reads and hashes them in order and keeps the parts up to
// the first one not yet sent, with the state of the hash of their bytes, so a later run goes on from there. A part the
// server already holds is read for the hash and not sent again. After a failure it starts no part and waits for the
// parts on their way, so the parts the server took are kept.
type flight struct {
	run      *run
	session  *session
	limit    int
	results  chan sentPart
	buffers  [][]byte
	states   map[int][]byte
	finished map[int]bool
	running  int
	failure  error
}

// sentPart is the answer to the upload of one part.
type sentPart struct {
	number int
	buffer []byte
	err    error
}

func newFlight(r *run, s *session) *flight {
	limit := int(max(1, min(maxPartsInFlight, maxBytesInFlight/max(s.up.PartSize, 1))))
	return &flight{
		run: r, session: s, limit: limit, results: make(chan sentPart, limit), buffers: nil, states: map[int][]byte{}, finished: map[int]bool{},
		running: 0, failure: nil,
	}
}

func (f *flight) send(ctx context.Context) error {
	for number := f.session.entry.PartsDone + 1; number <= f.session.up.PartCount && f.failure == nil; number++ {
		if f.running == f.limit {
			f.receive(ctx)
		}
		if f.failure == nil {
			f.start(ctx, number)
		}
	}
	for f.running > 0 {
		f.receive(ctx)
	}
	return f.failure
}

func (f *flight) start(ctx context.Context, number int) {
	s := f.session
	part, err := s.readPart(number, f.takeBuffer()[:s.getPartLength(number)])
	if err != nil {
		f.fail(err)
		return
	}
	state, err := s.hasher.Save()
	if err != nil {
		f.fail(fmt.Errorf("keep the hash of the stored bytes: %w", err))
		return
	}
	f.states[number] = state
	if slices.Contains(s.up.Done, number) {
		f.buffers = append(f.buffers, part)
		f.finish(ctx, number, int64(len(part)))
		return
	}
	f.running++
	go func() {
		f.results <- sentPart{number: number, buffer: part, err: f.run.deps.Uploads.PutPart(ctx, s.up, number, part)}
	}()
}

func (f *flight) takeBuffer() []byte {
	last := len(f.buffers) - 1
	if last < 0 {
		return make([]byte, f.session.up.PartSize)
	}
	buffer := f.buffers[last]
	f.buffers = f.buffers[:last]
	return buffer[:cap(buffer)]
}

func (f *flight) receive(ctx context.Context) {
	answer := <-f.results
	f.running--
	f.buffers = append(f.buffers, answer.buffer)
	if answer.err != nil {
		f.fail(answer.err)
		return
	}
	f.finish(ctx, answer.number, int64(len(answer.buffer)))
}

func (f *flight) finish(ctx context.Context, number int, length int64) {
	f.run.addSentBytes(length)
	f.finished[number] = true
	first, last := f.session.entry.PartsDone, f.session.entry.PartsDone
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
	if err := f.run.keep(ctx, f.session, last, state); err != nil {
		f.fail(err)
	}
}

func (f *flight) fail(err error) {
	if f.failure == nil {
		f.failure = err
	}
}
