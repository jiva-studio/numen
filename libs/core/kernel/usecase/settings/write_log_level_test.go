package settings_test

import (
	"slices"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/none"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/logs"
	settingsdomain "github.com/jiva-studio/numen/libs/core/kernel/domain/settings"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/settings"
)

// The level is saved as the logging level setting of the application, by its name.
func TestWriteLogLevelSavesTheLevelByName(t *testing.T) {
	var events []string
	file := &memoryFile{events: &events}
	declared := declare([]string{settingsdomain.AppOwner, "logging", "level"})
	write := settings.NewWriteSettings(settings.NewCheckSettings(jsonCodec{}, declared, nil, none.PluginSettings{}), file, refreshRecorder{&events})

	err := settings.NewWriteLogLevel(write).Execute(logs.LevelDebug)

	want := []settingsdomain.Setting{{Path: []string{settingsdomain.AppOwner, "logging", "level"}, JSON: `"debug"`}}
	if err != nil || !slices.EqualFunc(file.writes, want, func(a, b settingsdomain.Setting) bool {
		return slices.Equal(a.Path, b.Path) && a.JSON == b.JSON
	}) {
		t.Errorf("err = %v, writes = %+v", err, file.writes)
	}
}
