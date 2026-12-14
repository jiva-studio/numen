package connection_test

import (
	"reflect"
	"testing"

	connectiondomain "github.com/jiva-studio/numen/libs/core/kernel/domain/connection"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	settingsdomain "github.com/jiva-studio/numen/libs/core/kernel/domain/settings"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/connection"
	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
)

const shellRowsKey = "search.reranking"

func listShellRows(t *testing.T, stored map[string]map[string]any) []connectiondomain.Row {
	t.Helper()
	repository := &memoryRepository{connections: []connectiondomain.Connection{
		{ID: "c00000002", TypeID: "org.example.agents/heron", Name: "Heron"},
	}}
	types := fixedTypes{types: []connectiondomain.Type{
		agentType(agentsPluginID, "heron", true, taskOp),
		detectingType(agentsPluginID, "kite", true),
	}}
	detection := &answeredDetection{}
	deps := connection.NewDeps(repository, types, &memoryKeys{values: map[string]string{}}, &memoryUses{}, detection)
	settings := connection.NewConnectionRows(connection.ConnectionRowsSource{
		Connections: repository,
		Detected:    detection,
		ListPlugins: func() []plugin.Info { return nil },
		Declared: func(owner string) ([]manifest.Setting, bool) {
			declared := []manifest.Setting{{Key: shellRowsKey, Type: manifest.SettingTypeConnections, Operations: []string{taskOp}}}
			return declared, settingsdomain.IsAppOwner(owner)
		},
		ReadStored: func() (map[string]map[string]any, error) { return stored, nil },
		Codec:      rowsJSONCodec{},
	})
	rows, err := connection.NewListRows(deps, settings).Execute(settingsdomain.AppOwner, taskOp)
	if err != nil {
		t.Fatal(err)
	}
	return rows
}

func TestTheShellUsesTheDetectedConnectionWhileThePersonChoseNothing(t *testing.T) {
	rows := listShellRows(t, map[string]map[string]any{})

	want := []connectiondomain.Row{{ConnectionID: kiteID, Options: map[string]string{}, IsDiscovered: true}}
	if !reflect.DeepEqual(rows, want) {
		t.Errorf("rows = %v, want the detected Kite agent", rows)
	}
}

func TestTheShellUsesNoConnectionOnceThePersonRemovedEveryRow(t *testing.T) {
	rows := listShellRows(t, map[string]map[string]any{settingsdomain.AppOwner: {shellRowsKey: []any{}}})

	if len(rows) != 0 {
		t.Errorf("rows = %v, want none for the rows the person emptied", rows)
	}
}
