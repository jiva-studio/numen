// Package hostevents passes what the plugin host reports outside a call to the use cases that act on it.
package hostevents

import (
	plugindomain "github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/run"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/settings"
	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
)

// DependencyReport shows the provisioning of each dependency of a plugin as a task whose stop cancels the
// download of that dependency.
type DependencyReport struct {
	tasks  run.DependencyTasks
	cancel func(manifest.DependencyRequirement)
}

// NewDependencyReport returns the report over tasks; cancel stops the download of a dependency.
func NewDependencyReport(tasks run.DependencyTasks, cancel func(manifest.DependencyRequirement)) DependencyReport {
	return DependencyReport{tasks: tasks, cancel: cancel}
}

// Report shows the state status of the dependency req.
func (r DependencyReport) Report(req manifest.DependencyRequirement, status plugindomain.DependencyStatus) {
	r.tasks.Execute(req, status, func() { r.cancel(req) })
}

// FailureClearing tells the subscribers of the plugin changes when the host forgets the failure of a plugin.
type FailureClearing struct {
	changes *settings.PluginChanges
}

// NewFailureClearing returns the signal over changes.
func NewFailureClearing(changes *settings.PluginChanges) FailureClearing {
	return FailureClearing{changes: changes}
}

// SignalCleared tells every subscriber of the plugin changes that the failure of a plugin was cleared.
func (f FailureClearing) SignalCleared(string) { f.changes.Signal() }
