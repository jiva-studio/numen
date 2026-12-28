package dictate_test

import (
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/jiva-studio/numen/plugins/numen-compute/backend/domain/dictation"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/usecase/dictate"
)

func getResetTime() time.Time { return time.Date(2027, time.January, 13, 21, 38, 47, 0, time.UTC) }

func newLimitedRecognition() *recognition {
	listen := newRecognition(dictation.Transcript{Text: "Low tide.", IsFinal: true})
	listen.isEarly, listen.endErr = true, session.LimitReachedError{}
	return listen
}

func TestADictationThatReachesTheLimitReturnsAndReportsItUntilTheAllowanceResets(t *testing.T) {
	want := session.LimitReachedError{Until: getResetTime()}
	for name, prepare := range map[string]func(*recognition, *sound){
		"while the sound goes on":    func(_ *recognition, s *sound) { s.isOpen = true },
		"while a send fails":         func(r *recognition, _ *sound) { r.sendErr, r.isEndHeld = errServerDown, true },
		"after the end of the sound": func(r *recognition, _ *sound) { r.isEarly = false },
	} {
		t.Run(name, func(t *testing.T) {
			listen, audio, notice := newLimitedRecognition(), newSound("OggS one"), &limits{}
			prepare(listen, audio)
			use := dictate.New(dictate.Deps{
				Sessions: &sessions{token: "session-1"}, Audio: audio, Listener: listen, Usage: &allowance{resetsAt: want.Until}, Limits: notice,
			})
			var heard []dictation.Transcript

			err := use.Dictate(t.Context(), dictation.Request{SourceID: "memo-1", Language: "en"}, collect(&heard))

			if limit, isLimit := errors.AsType[session.LimitReachedError](err); !isLimit || limit != want {
				t.Errorf("err = %v, want %v", err, want)
			}
			if !slices.Equal(heard, []dictation.Transcript{{Text: "Low tide.", IsFinal: true}}) {
				t.Errorf("heard %+v, want the text before the limit", heard)
			}
			if !slices.Equal(notice.outcomes, []error{nil, want}) {
				t.Errorf("the notice got %v, want the answered open and then the limit", notice.outcomes)
			}
		})
	}
}

func TestADictationAtALimitWhoseEndCannotBeReadReturnsTheLimitWithoutATime(t *testing.T) {
	audio, notice := newSound("OggS one"), &limits{}
	audio.isOpen = true
	use := dictate.New(dictate.Deps{
		Sessions: &sessions{token: "session-1"}, Audio: audio, Listener: newLimitedRecognition(), Usage: &allowance{err: errServerDown}, Limits: notice,
	})

	err := use.Dictate(t.Context(), dictation.Request{SourceID: "memo-1", Language: "en"}, collect(&[]dictation.Transcript{}))

	if limit, isLimit := errors.AsType[session.LimitReachedError](err); !isLimit || !limit.Until.IsZero() || !errors.Is(err, errServerDown) {
		t.Errorf("err = %v, want the limit without a time and the failure of the read", err)
	}
	if !slices.Equal(notice.outcomes, []error{nil}) {
		t.Errorf("the notice got %v, want the answered open alone", notice.outcomes)
	}
}
