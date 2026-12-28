package connection_test

import (
	"slices"
	"testing"

	connectiondomain "github.com/jiva-studio/numen/libs/core/kernel/domain/connection"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	settingsdomain "github.com/jiva-studio/numen/libs/core/kernel/domain/settings"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/connection"
)

func listProvidersInOrder(t *testing.T, owner, chosen string) []string {
	t.Helper()
	repository := &memoryRepository{}
	types := fixedTypes{types: []connectiondomain.Type{detectingType("org.example.ibis", "voice", true), detectingType("org.example.kite", "voice", true)}}
	detection := listedDetection{ids: []string{"org.example.ibis/voice/one", "org.example.ibis/voice/two", "org.example.kite/voice/one"}}
	deps := connection.NewDeps(repository, types, &memoryKeys{values: map[string]string{}}, &memoryUses{}, detection)
	rows, err := connection.NewListRows(deps, connection.NewConnectionRows(connection.ConnectionRowsSource{
		Connections: repository, Detected: detection, Codec: rowsJSONCodec{},
		ListPlugins: func() []plugin.Info { return nil },
		GetProvider: func(string) (string, error) { return chosen, nil },
	})).Execute(owner, taskOp)
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, one := range rows {
		ids = append(ids, one.ConnectionID)
	}
	return ids
}

func TestTheConnectionsOfTheChosenProviderComeFirst(t *testing.T) {
	const ibisOne, ibisTwo, kite = "org.example.ibis/voice/one", "org.example.ibis/voice/two", "org.example.kite/voice/one"
	cases := map[string][]string{
		"org.example.kite":  {kite, ibisOne, ibisTwo},
		"org.example.ibis":  {ibisOne, ibisTwo, kite},
		"org.example.heron": {ibisOne, ibisTwo, kite},
		"":                  {ibisOne, ibisTwo, kite},
	}
	for chosen, want := range cases {
		if got := listProvidersInOrder(t, settingsdomain.AppOwner, chosen); !slices.Equal(got, want) {
			t.Errorf("with %q chosen the rows are %v, want %v", chosen, got, want)
		}
	}
}

// listedDetection has the detected connections of the ids.
type listedDetection struct{ ids []string }

func (d listedDetection) ListDetected() []connectiondomain.Connection {
	listed := make([]connectiondomain.Connection, 0, len(d.ids))
	for _, id := range d.ids {
		typeID, name, _ := connectiondomain.SplitDetectedID(id)
		listed = append(listed, connectiondomain.Connection{ID: id, TypeID: typeID, Name: name})
	}
	return listed
}

func (listedDetection) IsPending(string) bool { return false }

func (listedDetection) Detect(string) {}

func (listedDetection) Refresh() {}

func (listedDetection) WatchChanges() (<-chan struct{}, func()) { return nil, func() {} }
