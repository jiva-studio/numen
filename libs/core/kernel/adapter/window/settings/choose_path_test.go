package settings

import (
	"context"
	"errors"
	"testing"

	"connectrpc.com/connect"

	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	settingsdomain "github.com/jiva-studio/numen/libs/core/kernel/domain/settings"
	setting "github.com/jiva-studio/numen/libs/core/kernel/usecase/settings"
	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
)

type fileDialog struct{ path string }

func (d fileDialog) ChooseFolder(context.Context, string, string) (string, bool, error) {
	return "", false, nil
}

func (d fileDialog) ChooseFile(context.Context, string, string, []string) (string, bool, error) {
	return d.path, true, nil
}

func choosePathWith(write func([]settingsdomain.Setting) error) *PathChooser {
	declared := func() []plugin.Info {
		return []plugin.Info{{ID: "tools", Settings: []plugin.Setting{{Key: "binary", Type: manifest.SettingTypeFile}}}}
	}
	return NewPathChooser(setting.NewChoosePluginPath(fileDialog{path: "/bin/tool"}, declared, write))
}

func TestChoosePluginPathAnswersTheReasonTheSettingRefusesThePath(t *testing.T) {
	refusal := errors.New("binary: the file is not executable")
	chooser := choosePathWith(func([]settingsdomain.Setting) error {
		return settingsdomain.NewNotASettingError(refusal)
	})

	response, err := chooser.ChoosePluginPath(t.Context(), connect.NewRequest(&v1.ChoosePluginPathRequest{PluginId: "tools", Key: "binary"}))
	if err != nil {
		t.Fatal(err)
	}
	if response.Msg.GetProblem() != refusal.Error() {
		t.Errorf("the problem is %q", response.Msg.GetProblem())
	}
}

func TestChoosePluginPathAnswersNoProblemForAWrittenPath(t *testing.T) {
	chooser := choosePathWith(func([]settingsdomain.Setting) error { return nil })

	response, err := chooser.ChoosePluginPath(t.Context(), connect.NewRequest(&v1.ChoosePluginPathRequest{PluginId: "tools", Key: "binary"}))
	if err != nil || response.Msg.GetProblem() != "" || response.Msg.GetPath() != "/bin/tool" {
		t.Errorf("the answer is %v, %v", response, err)
	}
}
