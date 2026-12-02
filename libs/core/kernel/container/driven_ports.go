package container

import (
	settingsadapter "github.com/jiva-studio/numen/libs/core/kernel/adapter/settings"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/settings"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/connection"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/pluginhealth"
	settingsusecase "github.com/jiva-studio/numen/libs/core/kernel/usecase/settings"
)

type refreshOnAnswer struct{ options *connection.Options }

func (r refreshOnAnswer) HandleAnswer(connectionID string) { r.options.RefreshRunning(connectionID) }

type reportSearchSourceRead struct {
	report *pluginhealth.ReportSearchSource
}

func (r reportSearchSourceRead) ReportRead(pluginID string, readErr error) {
	r.report.Execute(pluginID, readErr)
}

type settingValues struct {
	list  *settingsusecase.ListSettingValues
	parts settingsParts
}

func (s settingValues) Read() (settings.Values, error) {
	values, err := s.list.Execute()
	settingsadapter.AddDetectedConnectionIDs(values, s.parts.Detection)
	return values, err
}

func (s settingValues) GetInitial() settings.Values {
	values, err := s.list.ListDefaults()
	if err != nil {
		s.parts.HandleError(err)
	}
	return values
}
