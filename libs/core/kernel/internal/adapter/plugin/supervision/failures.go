package supervision

import (
	"context"
	"errors"
	"strings"
	"unicode/utf8"

	plugindomain "github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/lifecycle"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapterlib/errsink"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapterlib/eventbus"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapterlib/failureevents"
	"github.com/jiva-studio/numen/libs/core/kernel/port/machineport"
)

// HealthItems is the list of health items the failures of the starts are kept in, as the item
// plugin.HealthKeyStart of each plugin.
type HealthItems interface {
	Set(item plugindomain.HealthItem)
	Remove(pluginID, key string)
}

// Failures keeps the plugins whose start failed, lists each as the start health item of the plugin, and
// forgets a failure once the plugin starts or is switched on or off.
type Failures struct {
	sups   *Supervisors
	clock  machineport.Clock
	errs   *errsink.Sink
	health HealthItems
	events *failureevents.Events
}

// SetOnFailure registers a callback for recorded plugin failures.
func (f *Failures) SetOnFailure(fn func(plugindomain.Failure)) {
	f.events.SetOnFailure(fn)
}

// NewFailures returns the failures of the plugins the supervisors track, listed in health. Problems the
// host meets go to errs.
func NewFailures(sups *Supervisors, clock machineport.Clock, errs *errsink.Sink, health HealthItems) *Failures {
	return &Failures{sups: sups, clock: clock, errs: errs, health: health, events: &failureevents.Events{}}
}

// SetErrorHandler registers a callback for problems the host meets outside a call, such as a failed shutdown.
func (f *Failures) SetErrorHandler(handler eventbus.ErrorHandler) {
	f.errs.Set(handler)
}

// SetOnFailureCleared registers a callback invoked with the id of a plugin whose failure the host forgets, because the plugin started, was enabled or was disabled.
func (f *Failures) SetOnFailureCleared(fn func(pluginID string)) {
	f.events.SetOnCleared(fn)
}

// IsPluginSuspended reports whether the last start of the plugin failed, which holds it suspended until
// its failure is cleared.
func (f *Failures) IsPluginSuspended(pluginID string) bool {
	sup, ok := f.sups.Get(pluginID)
	return ok && sup.Failure.GetCause() != nil
}

func newFailure(pluginID, name string, sup *lifecycle.Supervisor, cause error) plugindomain.Failure {
	return plugindomain.Failure{
		PluginID: pluginID,
		Name:     name,
		Reason:   lifecycle.DescribeFailure(cause),
		Detail:   createStartDetail(cause),
		At:       sup.Failure.GetFailedAt(),
	}
}

// maxStartDetailRunes is the room for the detail of a failed start that holds lines of stderr: the cause
// is kept whole, the oldest lines go first, and a newest line too long for the room left keeps its end
// behind "…". The detail of any other health item stays within plugindomain.MaxHealthDetail.
const maxStartDetailRunes = 2000

func createStartDetail(cause error) string {
	if withLines, ok := errors.AsType[*stderrLinesError](cause); ok {
		return fitStartDetail(cause.Error(), withLines.lines)
	}
	return cutRunes(cause.Error(), plugindomain.MaxHealthDetail)
}

func fitStartDetail(cause string, lines []string) string {
	const separator = "\n\n"
	room := maxStartDetailRunes - utf8.RuneCountInString(cause) - utf8.RuneCountInString(separator)
	if len(lines) == 0 || room < 2 {
		return cutRunes(cause, maxStartDetailRunes)
	}
	first, used := len(lines), 0
	for first > 0 {
		size := utf8.RuneCountInString(lines[first-1])
		if first < len(lines) {
			size++
		}
		if used+size > room {
			break
		}
		used += size
		first--
	}
	if first == len(lines) {
		newest := []rune(lines[len(lines)-1])
		return cause + separator + "…" + string(newest[len(newest)-(room-1):])
	}
	return cause + separator + strings.Join(lines[first:], "\n")
}

func cutRunes(text string, limit int) string {
	if runes := []rune(text); len(runes) > limit {
		return string(runes[:limit])
	}
	return text
}

// Get returns the failure of the plugin's last start, or nil.
func (f *Failures) Get(pluginID, name string) *plugindomain.Failure {
	sup, ok := f.sups.Get(pluginID)
	if !ok {
		return nil
	}
	cause := sup.Failure.GetCause()
	if cause == nil {
		return nil
	}
	failure := newFailure(pluginID, name, sup, cause)
	return &failure
}

func (f *Failures) list(failure plugindomain.Failure) {
	f.health.Set(plugindomain.HealthItem{
		PluginID: failure.PluginID,
		Key:      plugindomain.HealthKeyStart,
		Severity: plugindomain.HealthError,
		Text:     failure.Reason,
		Detail:   failure.Detail,
		Action: &plugindomain.HealthAction{
			Command: plugindomain.AppCommandOpenSettings,
			Values:  map[string]string{plugindomain.OpenSettingsPlugin: failure.PluginID},
		},
	})
	f.events.ReportFailure(failure)
}

// FailActivation sets a plugin whose start failed dormant, and records and lists the failure unless ctx ended. A start
// the supervisor no longer runs, named by its signal, changes nothing.
func (f *Failures) FailActivation(ctx context.Context, pluginID, name string, sup *lifecycle.Supervisor, start <-chan struct{}, cause error) {
	if !isActivatingFor(sup, start) {
		return
	}
	sup.SetDormant(cause)
	if ctx.Err() == nil {
		sup.Failure.Record(f.clock.Now(), cause)
		f.list(newFailure(pluginID, name, sup, cause))
	}
}

// RecordActivationFailure records why a plugin failed outside its start, and returns the failure unless the plugin had one.
func (f *Failures) RecordActivationFailure(pluginID, name string, cause error) *plugindomain.Failure {
	sup, ok := f.sups.Get(pluginID)
	if !ok || !sup.Failure.Record(f.clock.Now(), cause) {
		return nil
	}
	failure := newFailure(pluginID, name, sup, cause)
	f.list(failure)
	return &failure
}

// ClearFailure forgets the failure of the plugin, which makes it startable again.
func (f *Failures) ClearFailure(pluginID string) {
	if sup, ok := f.sups.Get(pluginID); ok && sup != nil {
		f.Clear(pluginID, sup)
	}
}

// Clear forgets the failure of the supervisor of a plugin, takes its start item out of the list and tells
// the callback registered.
func (f *Failures) Clear(pluginID string, sup *lifecycle.Supervisor) {
	f.ForgetTargetReport(pluginID)
	if !sup.Failure.Clear() {
		return
	}
	f.health.Remove(pluginID, plugindomain.HealthKeyStart)
	f.events.ReportCleared(pluginID)
}

// ForgetTargetReport forgets that the failure of a plugin was reported through a listener.
func (f *Failures) ForgetTargetReport(pluginID string) {
	f.events.ForgetTargetReport(pluginID)
}

// MarkTargetResult records the result of starting a plugin for a listener and returns whether a failure was reported before.
func (f *Failures) MarkTargetResult(pluginID string, err error) (wasReported bool) {
	return f.events.MarkTargetResult(pluginID, err)
}
