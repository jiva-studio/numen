package dictate_test

import (
	"context"
	"errors"
	"io"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/jiva-studio/numen/plugins/numen-compute/backend/domain/dictation"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/domain/usage"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/ports"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/usecase/dictate"
)

const oggFormat = "audio/ogg"

var (
	errServerDown   = errors.New("the Compute server is down")
	errWindowClosed = errors.New("the dictation window was closed")
)

// sessions is the sign-in of the device: each sign-in opens the next token, and a step fails where a test sets it.
type sessions struct {
	mu         sync.Mutex
	token      string
	getErrs    []error
	refreshErr error
	refreshed  []string
}

func (s *sessions) GetAccess(context.Context) (session.Access, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.getErrs) > 0 {
		err := s.getErrs[0]
		s.getErrs = s.getErrs[1:]
		if err != nil {
			return session.Access{}, err
		}
	}
	return session.Access{Token: s.token, Addresses: session.Addresses{Server: "https://compute.example.org", SignInServer: ""}}, nil
}

func (s *sessions) Refresh(_ context.Context, failed string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.refreshed = append(s.refreshed, failed)
	if s.refreshErr != nil {
		return s.refreshErr
	}
	s.token = "session-2"
	return nil
}

// sound is an audio session of the core: its chunks, then the end, a failure, or a wait for the cancel.
type sound struct {
	chunks   []dictation.Chunk
	end      error
	isOpen   bool
	openErr  error
	isClosed bool
}

func (s *sound) ReadAudio(context.Context, string) (ports.AudioStream, error) {
	if s.openErr != nil {
		return nil, s.openErr
	}
	return s, nil
}

func (s *sound) Read(ctx context.Context) (dictation.Chunk, error) {
	if len(s.chunks) > 0 {
		chunk := s.chunks[0]
		s.chunks = s.chunks[1:]
		return chunk, nil
	}
	if s.isOpen {
		<-ctx.Done()
		return dictation.Chunk{}, ctx.Err()
	}
	return dictation.Chunk{}, s.end
}

func (s *sound) Close() error {
	s.isClosed = true
	return nil
}

// recognition is the recognition of the server: the texts it sends once the sound has ended, a failure it ends with,
// or an end before the sound has, which is endErr where a test sets it. A held finish and a held end wait for the
// cancel, and a failure waits for that finish to start.
type recognition struct {
	mu            sync.Mutex
	tokens        []string
	streams       []dictation.Stream
	refusals      int
	openErr       error
	sent          [][]byte
	sendErr       error
	finished      chan struct{}
	texts         []dictation.Transcript
	failure       error
	isEarly       bool
	isClosed      bool
	finishErr     error
	endErr        error
	isEndHeld     bool
	isFinishHeld  bool
	finishStarted chan struct{}
	firstSent     chan struct{}
	sentOnce      sync.Once
}

func newRecognition(texts ...dictation.Transcript) *recognition {
	return &recognition{finished: make(chan struct{}), texts: texts, firstSent: make(chan struct{}), finishStarted: make(chan struct{})}
}

func (r *recognition) OpenListen(_ context.Context, _, token string, stream dictation.Stream) (ports.ListenStream, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.tokens = append(r.tokens, token)
	r.streams = append(r.streams, stream)
	if r.refusals > 0 {
		r.refusals--
		return nil, session.ErrUnauthenticated
	}
	if r.openErr != nil {
		return nil, r.openErr
	}
	return r, nil
}

func (r *recognition) Send(_ context.Context, chunk []byte) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.sendErr != nil {
		return r.sendErr
	}
	r.sent = append(r.sent, chunk)
	r.sentOnce.Do(func() { close(r.firstSent) })
	return nil
}

func (r *recognition) Finish(ctx context.Context) error {
	if r.isFinishHeld {
		close(r.finishStarted)
		<-ctx.Done()
		return ctx.Err()
	}
	if r.finishErr != nil {
		return r.finishErr
	}
	close(r.finished)
	return nil
}

func (r *recognition) Receive(ctx context.Context) (dictation.Transcript, error) {
	if r.failure != nil {
		if r.isFinishHeld {
			<-r.finishStarted
		}
		return dictation.Transcript{}, r.failure
	}
	if !r.isEarly {
		if err := r.awaitFinish(ctx); err != nil {
			return dictation.Transcript{}, err
		}
	}
	if heard, isHeard := r.takeText(); isHeard {
		return heard, nil
	}
	if r.isEndHeld {
		<-ctx.Done()
	}
	if r.endErr != nil {
		return dictation.Transcript{}, r.endErr
	}
	return dictation.Transcript{}, io.EOF
}

func (r *recognition) takeText() (dictation.Transcript, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.texts) == 0 {
		return dictation.Transcript{}, false
	}
	heard := r.texts[0]
	r.texts = r.texts[1:]
	return heard, true
}

func (r *recognition) awaitFinish(ctx context.Context) error {
	select {
	case <-r.finished:
		return nil
	default:
	}
	select {
	case <-r.finished:
		return nil
	case <-ctx.Done():
		return errors.Join(session.ErrUnreachable, ctx.Err())
	}
}

func (r *recognition) Close() error {
	r.isClosed = true
	return nil
}

// allowance is the usage of an account at its limit: when the allowance resets, or a failed read.
type allowance struct {
	resetsAt time.Time
	err      error
}

func (a *allowance) GetUsage(context.Context) (usage.Usage, error) {
	return usage.Usage{Percent: 100, ResetsAt: a.resetsAt}, a.err
}

// limits keeps the outcomes the notice of the limit was given.
type limits struct{ outcomes []error }

func (l *limits) Update(_ context.Context, err error) { l.outcomes = append(l.outcomes, err) }

func newSound(chunks ...string) *sound {
	audio := &sound{end: io.EOF}
	for _, chunk := range chunks {
		audio.chunks = append(audio.chunks, dictation.Chunk{Data: []byte(chunk), Format: oggFormat})
	}
	return audio
}

func dictateWith(t *testing.T, sign *sessions, audio *sound, listen *recognition, send func(dictation.Transcript) error) error {
	t.Helper()
	use := dictate.New(dictate.Deps{Sessions: sign, Audio: audio, Listener: listen, Usage: &allowance{}, Limits: &limits{}})
	return use.Dictate(t.Context(), dictation.Request{SourceID: "memo-1", Language: "de"}, send)
}

func collect(heard *[]dictation.Transcript) func(dictation.Transcript) error {
	return func(one dictation.Transcript) error {
		*heard = append(*heard, one)
		return nil
	}
}

func TestADictationSendsTheSoundAndReturnsTheTextsOfTheServer(t *testing.T) {
	audio := newSound("OggS one", "OggS two")
	listen := newRecognition(dictation.Transcript{Text: "Low tide", IsFinal: false}, dictation.Transcript{Text: "Low tide at noon.", IsFinal: true})
	var heard []dictation.Transcript

	err := dictateWith(t, &sessions{token: "session-1"}, audio, listen, collect(&heard))

	if err != nil {
		t.Fatal(err)
	}
	if want := []dictation.Transcript{{Text: "Low tide", IsFinal: false}, {Text: "Low tide at noon.", IsFinal: true}}; !slices.Equal(heard, want) {
		t.Errorf("heard %+v, want %+v", heard, want)
	}
	if len(listen.sent) != 2 || string(listen.sent[1]) != "OggS two" || listen.streams[0] != (dictation.Stream{Format: oggFormat, Language: "de"}) {
		t.Errorf("sent %q for %+v, want both chunks for ogg in German", listen.sent, listen.streams)
	}
	if !audio.isClosed || !listen.isClosed {
		t.Errorf("sound closed %v, recognition closed %v, want both closed", audio.isClosed, listen.isClosed)
	}
}

func TestADictationOfNoSoundOpensNoRecognition(t *testing.T) {
	listen := newRecognition()

	err := dictateWith(t, &sessions{token: "session-1"}, newSound(), listen, collect(&[]dictation.Transcript{}))

	if err != nil || len(listen.tokens) != 0 {
		t.Errorf("err = %v after %d recognitions, want none", err, len(listen.tokens))
	}
}

func TestADictationReturnsTheFailureOfTheSoundBeforeTheRecognition(t *testing.T) {
	for name, audio := range map[string]*sound{
		"a session the core does not give": {openErr: dictation.ErrNoAudio, end: io.EOF},
		"a first read that fails":          {end: dictation.ErrNoAudio},
	} {
		listen := newRecognition()

		err := dictateWith(t, &sessions{token: "session-1"}, audio, listen, collect(&[]dictation.Transcript{}))

		if !errors.Is(err, dictation.ErrNoAudio) || len(listen.tokens) != 0 {
			t.Errorf("%s: err = %v after %d recognitions, want ErrNoAudio and none", name, err, len(listen.tokens))
		}
	}
}

func TestADictationOpensTheRecognitionOnceMoreAfterANewSignIn(t *testing.T) {
	listen := newRecognition(dictation.Transcript{Text: "Low tide.", IsFinal: true})
	listen.refusals = 1
	sign := &sessions{token: "session-1"}

	err := dictateWith(t, sign, newSound("OggS one"), listen, collect(&[]dictation.Transcript{}))

	if err != nil || !slices.Equal(listen.tokens, []string{"session-1", "session-2"}) || !slices.Equal(sign.refreshed, []string{"session-1"}) {
		t.Errorf("err = %v, tokens %q, refreshed %q, want the second token after a refresh of the first", err, listen.tokens, sign.refreshed)
	}
}

func TestADictationReturnsTheFailureOfTheSignIn(t *testing.T) {
	cases := map[string]*sessions{
		"the first access":      {token: "session-1", getErrs: []error{errServerDown}},
		"the refresh":           {token: "session-1", refreshErr: errServerDown},
		"the access after that": {token: "session-1", getErrs: []error{nil, errServerDown}},
	}
	for name, sign := range cases {
		listen := newRecognition()
		listen.refusals = 1

		err := dictateWith(t, sign, newSound("OggS one"), listen, collect(&[]dictation.Transcript{}))

		if !errors.Is(err, errServerDown) {
			t.Errorf("%s: err = %v, want the failure", name, err)
		}
	}
	listen := newRecognition()
	listen.openErr = errServerDown
	if err := dictateWith(t, &sessions{token: "session-1"}, newSound("OggS one"), listen, collect(&[]dictation.Transcript{})); !errors.Is(err, errServerDown) {
		t.Errorf("a recognition that does not open gave %v, want the failure", err)
	}
}

func TestADictationWhoseSoundFailsToSendReturnsTheFailure(t *testing.T) {
	for name, fail := range map[string]func(*recognition, *sound){
		"a failed send":       func(r *recognition, _ *sound) { r.sendErr = errServerDown },
		"a failed finish":     func(r *recognition, _ *sound) { r.finishErr = errServerDown },
		"a failed later read": func(_ *recognition, s *sound) { s.end = errServerDown },
	} {
		listen := newRecognition(dictation.Transcript{Text: "Low tide.", IsFinal: true})
		audio := newSound("OggS one")
		fail(listen, audio)

		err := dictateWith(t, &sessions{token: "session-1"}, audio, listen, collect(&[]dictation.Transcript{}))

		if !errors.Is(err, errServerDown) || errors.Is(err, dictation.ErrEndedEarly) || errors.Is(err, context.Canceled) {
			t.Errorf("%s: err = %v, want the failure alone", name, err)
		}
	}
}

func TestADictationThatTheServerEndsBeforeTheSoundEndedReturnsErrEndedEarly(t *testing.T) {
	audio := newSound("OggS one")
	audio.isOpen = true
	listen := newRecognition(dictation.Transcript{Text: "Low tide.", IsFinal: true})
	listen.isEarly = true
	var heard []dictation.Transcript

	err := dictateWith(t, &sessions{token: "session-1"}, audio, listen, collect(&heard))

	if !errors.Is(err, dictation.ErrEndedEarly) || len(heard) != 1 {
		t.Errorf("err = %v after %d texts, want ErrEndedEarly after the text", err, len(heard))
	}
}

func TestADictationReturnsTheFailureOfTheRecognitionWhileTheSoundGoesOn(t *testing.T) {
	audio := newSound("OggS one")
	audio.isOpen = true
	listen := newRecognition()
	listen.failure = errServerDown

	err := dictateWith(t, &sessions{token: "session-1"}, audio, listen, collect(&[]dictation.Transcript{}))

	if !errors.Is(err, errServerDown) || errors.Is(err, dictation.ErrEndedEarly) {
		t.Errorf("err = %v, want the failure of the recognition", err)
	}
}

func TestADictationEndsWhenTheWindowStopsTakingTexts(t *testing.T) {
	audio := newSound("OggS one")
	listen := newRecognition(dictation.Transcript{Text: "Low tide.", IsFinal: true}, dictation.Transcript{Text: "High water.", IsFinal: true})
	calls := 0

	err := dictateWith(t, &sessions{token: "session-1"}, audio, listen, func(dictation.Transcript) error {
		calls++
		return errWindowClosed
	})

	if !errors.Is(err, errWindowClosed) || calls != 1 {
		t.Errorf("err = %v after %d texts, want the closed window after one", err, calls)
	}
}

func TestACanceledDictationReturnsTheCancel(t *testing.T) {
	audio := newSound("OggS one")
	audio.isOpen = true
	ctx, cancel := context.WithCancel(t.Context())
	listen := newRecognition()
	use := dictate.New(dictate.Deps{Sessions: &sessions{token: "session-1"}, Audio: audio, Listener: listen, Usage: &allowance{}, Limits: &limits{}})
	go func() {
		<-listen.firstSent
		cancel()
	}()

	err := use.Dictate(ctx, dictation.Request{SourceID: "memo-1", Language: "en"}, collect(&[]dictation.Transcript{}))

	if !errors.Is(err, context.Canceled) || errors.Is(err, session.ErrUnreachable) {
		t.Errorf("err = %v, want the cancel alone", err)
	}
}

func TestADictationCanceledAfterTheSoundEndedReturnsTheCancelAndKeepsTheTextsReceived(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	listen := newRecognition(dictation.Transcript{Text: "Low tide.", IsFinal: true}, dictation.Transcript{Text: "High water.", IsFinal: true})
	use := dictate.New(dictate.Deps{Sessions: &sessions{token: "session-1"}, Audio: newSound("OggS one"), Listener: listen, Usage: &allowance{}, Limits: &limits{}})
	var heard []dictation.Transcript

	err := use.Dictate(ctx, dictation.Request{SourceID: "memo-1", Language: "en"}, func(one dictation.Transcript) error {
		heard = append(heard, one)
		cancel()
		return nil
	})

	if !errors.Is(err, context.Canceled) || len(heard) != 2 {
		t.Errorf("err = %v after texts %+v, want the cancel after both texts", err, heard)
	}
}

func TestADictationWhoseRecognitionFailsWhileTheFinishWaitsReturnsTheFailure(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	listen := newRecognition()
	listen.failure, listen.isFinishHeld = errServerDown, true
	use := dictate.New(dictate.Deps{Sessions: &sessions{token: "session-1"}, Audio: newSound("OggS one"), Listener: listen, Usage: &allowance{}, Limits: &limits{}})

	err := use.Dictate(ctx, dictation.Request{SourceID: "memo-1", Language: "en"}, collect(&[]dictation.Transcript{}))

	if !errors.Is(err, errServerDown) || errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("err = %v, want the failure of the recognition before the deadline", err)
	}
}
