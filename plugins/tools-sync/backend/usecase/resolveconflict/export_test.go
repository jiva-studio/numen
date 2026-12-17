package resolveconflict

// The errors that end a conflict without settling it.
var (
	ErrFileChanged = errFileChanged
	ErrNoRoom      = errNoRoom
	ErrNoFreeName  = errNoFreeName
)
