package transcribe

import (
	"errors"
	"math"
	"strconv"

	"github.com/jiva-studio/numen/plugins/numen-compute/backend/domain/session"
)

// GetFailureText returns the key of the sentence a person reads for the failure of a transcription of the recording at
// path, and its params. It reports false for a technical error, which has no key.
func GetFailureText(path string, err error) (key string, params map[string]string, isKnown bool) {
	if errors.Is(err, ErrAlreadyTranscribing) {
		return "error.alreadyTranscribing", map[string]string{"path": path}, true
	}
	if limit, isLimit := errors.AsType[session.LimitReachedError](err); isLimit {
		if limit.IsFreeUsePaused {
			return "error.freeUsePaused", nil, true
		}
		return "error.limitReached", nil, true
	}
	if limited, isLimited := errors.AsType[session.SignInLimitedError](err); isLimited {
		minutes := max(1, int(math.Ceil(limited.RetryAfter.Minutes())))
		return "error.signInLimited", map[string]string{"minutes": strconv.Itoa(minutes)}, true
	}
	for _, one := range []struct {
		target error
		key    string
	}{
		{errClosed, "error.closed"},
		{session.ErrNoIdentity, "error.noIdentity"},
		{session.ErrUnauthenticated, "error.sessionRefused"},
		{session.ErrUnreachable, "error.serverUnreachable"},
		{session.ErrUpdateRequired, "error.updateRequired"},
		{session.ErrInsecureAddress, "error.insecureAddress"},
	} {
		if errors.Is(err, one.target) {
			return one.key, nil, true
		}
	}
	return "", nil, false
}
