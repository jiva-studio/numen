package searchquery

import "errors"

var (
	// ErrLimitExceeded is a query that exceeds a limit other than those of its text.
	ErrLimitExceeded = errors.New("the query exceeds a limit")
	// ErrNoMeaningSource is returned for a query with a meaning term while no plugin supplies a source of meaning.
	ErrNoMeaningSource = errors.New("the query uses meaning, and the installation has no source of meaning")
)
