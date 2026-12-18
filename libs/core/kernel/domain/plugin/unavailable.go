package plugin

import (
	"errors"

	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

// UnavailableReason is why no plugin answers.
type UnavailableReason int

const (
	// NotInstalled is no installed plugin to answer.
	NotInstalled UnavailableReason = iota + 1
	// Disabled is every plugin that would answer switched off, by its setting or by safe mode.
	Disabled
	// Failed is a plugin that could not be started or reached.
	Failed
	// WithoutBackend is a plugin that declares no backend, so there is nothing to start.
	WithoutBackend
	// RequirementUnmet is a plugin whose manifest requires a condition of the host that does not hold, so it is not started.
	RequirementUnmet
	// NotStarted is a plugin whose process does not run, for a call that must not start it.
	NotStarted
)

// UnavailableError is a plugin, or a capability, that no plugin answers for, and why. It is
// domain.ErrUnavailable. Requirement names the condition that does not hold when the reason is RequirementUnmet.
type UnavailableError struct {
	Capability  string
	PluginID    string
	Reason      UnavailableReason
	Requirement string
	Err         error
}

// Error reports what is unavailable and why.
func (e *UnavailableError) Error() string {
	subject := "plugin " + e.PluginID
	if e.PluginID == "" {
		subject = "the plugin for " + e.Capability
	}
	var response string
	switch e.Reason {
	case NotInstalled:
		response = subject + " is not installed"
	case Disabled:
		response = subject + " is disabled"
	case WithoutBackend:
		response = subject + " has no backend"
	case RequirementUnmet:
		response = subject + " is not started"
	case NotStarted:
		response = subject + " is not running"
	default:
		response = subject + " failed to start"
	}
	if e.Err != nil {
		return response + ": " + e.Err.Error()
	}
	return response
}

// Is reports that the error is domain.ErrUnavailable.
func (e *UnavailableError) Is(target error) bool {
	return target == domain.ErrUnavailable
}

// Unwrap returns the cause the host gave.
func (e *UnavailableError) Unwrap() error {
	return e.Err
}

// ErrSafeMode is the cause of plugin unavailability when safe mode suppresses activation.
var ErrSafeMode = errors.New("plugin host is running in safe mode")

// ErrNotPersistent is a plugin that asks to keep a backend its manifest does not declare persistent.
var ErrNotPersistent = errors.New("the backend of the plugin is not persistent")
