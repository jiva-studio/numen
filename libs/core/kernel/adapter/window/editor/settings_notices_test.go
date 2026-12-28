package editor

import (
	"maps"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/settings"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/run"
)

func TestTheNoticesOfTheSettingsReachTheWindowAsNoticesAndNotAsFailedTasks(t *testing.T) {
	t.Parallel()
	notice := settings.Notice{Text: "settings.pluginMissing", Params: map[string]string{"owner": "md.numen.proofreading"}}
	state := newTestWindow(run.NewTasks(), nil, nil)

	NewInstallation(state.PageAccess, Lifecycle{}, nil, nil).Report([]settings.Notice{notice})

	tasks := state.Window.Tasks.List()
	if len(tasks) != 1 || tasks[0].About != notice.Text || !maps.Equal(tasks[0].Params, notice.Params) {
		t.Fatalf("the notice is not among the tasks: %+v", tasks)
	}
	if tasks[0].Error != "" {
		t.Errorf("the notice is a failed task: %q", tasks[0].Error)
	}
}
