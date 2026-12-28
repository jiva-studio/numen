package searchquery

import "errors"

var (
	// ErrLimitExceeded is a query that exceeds a limit other than those of its text.
	ErrLimitExceeded = errors.New("the query exceeds a limit")
	// ErrNoMeaningSource is returned for a query with a meaning term while no plugin supplies a source of meaning.
	ErrNoMeaningSource = errors.New("the query uses meaning, and the installation has no source of meaning")
	// ErrNoLinks is a query with a link function in an installation that reads no links.
	ErrNoLinks = errors.New("the query uses a link function, and the installation reads no links")
)

// LimitError is a query that exceeds a limit. Message is a key of the sentences of libs/shared/protocol/texts with
// the values of Params.
type LimitError struct {
	Message string
	Params  map[string]string
}

func (e *LimitError) Error() string { return ErrLimitExceeded.Error() + ": " + e.Message }

// Unwrap returns ErrLimitExceeded.
func (e *LimitError) Unwrap() error { return ErrLimitExceeded }
