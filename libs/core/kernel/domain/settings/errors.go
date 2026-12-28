// Package settings holds the settings of this installation, the models they name and the errors that fail a write.
package settings

import "errors"

// ErrNotASetting is a value the settings cannot be read out of again: one that
// is not JSON, one of the wrong shape, or a number past what its setting goes
// to. Nothing is written, and the value is the caller's to correct.
var ErrNotASetting = errors.New("the settings cannot be read out of that value")

// ErrWrittenNotAnswered is the error of a write that is persisted and whose answer cannot be made.
var ErrWrittenNotAnswered = errors.New("the settings are written and cannot be answered")

// The reasons a setting of type file does not accept a path.
var (
	ErrPathNotFound    = errors.New("not found")
	ErrPathNotAFile    = errors.New("not a file")
	ErrPathNotAccepted = errors.New("wrong type of file")
)

// NotASettingError is ErrNotASetting with the reason the value is refused. It matches ErrNotASetting and
// Reason through errors.Is.
type NotASettingError struct {
	Reason error
}

func NewNotASettingError(reason error) *NotASettingError {
	return &NotASettingError{Reason: reason}
}

func (e *NotASettingError) Error() string {
	return ErrNotASetting.Error() + ": " + e.Reason.Error()
}

func (e *NotASettingError) Unwrap() []error {
	return []error{ErrNotASetting, e.Reason}
}
