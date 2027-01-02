package settings_test

import (
	"encoding/json"
	"fmt"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/settings"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/connection"
	settingsdomain "github.com/jiva-studio/numen/libs/core/kernel/domain/settings"
	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
)

const (
	rowsPluginID = "md.numen.tools.proofreading"
	kiteAgentID  = "org.example.agents/kite/Kite agent"
	heronTypeID  = "org.example.agents/heron"
	heronAgentID = heronTypeID + "/Heron agent"
	wrenAgentID  = "org.example.gone/wren/Wren agent"
)

// fixedDetection has detected Kite agent of the type kite, and the provider of the type heron has not answered yet.
type fixedDetection struct{}

func (fixedDetection) ListDetected() []connection.Connection {
	return []connection.Connection{{ID: kiteAgentID, TypeID: "org.example.agents/kite", Name: "Kite agent"}}
}

func (fixedDetection) IsPending(typeID string) bool { return typeID == heronTypeID }

func (fixedDetection) Detect(string) {}

func (fixedDetection) Refresh() {}

func (fixedDetection) WatchChanges() (<-chan struct{}, func()) { return nil, func() {} }

func declaredWithRows(owner string) ([]manifest.Setting, bool) {
	switch owner {
	case rowsPluginID:
		return []manifest.Setting{
			{Key: "connections", Type: "connections", Title: "Connections", Operations: []string{"llm.complete"}, Max: new(float64(2)), Discover: true},
			{Key: "label", Type: "string", Title: "Label"},
		}, true
	case "md.numen.engines.embeddings":
		return []manifest.Setting{
			{Key: "source", Type: "enum", Title: "Source", Options: manifest.SettingOptions{{Value: "local"}, {Value: "connection"}}},
			{Key: "connections", Type: "connections", Title: "Connections", Operations: []string{"llm.embed"}, Max: new(float64(1))},
		}, true
	}
	return nil, false
}

func knownConnections(name string) ([]string, bool) {
	if name == settingsdomain.RegistryConnections {
		return []string{"c1f0a9e20", "c77b01d40"}, true
	}
	return nil, false
}

func TestDetectionRegistriesHandleMissingProviders(t *testing.T) {
	for _, registry := range []settingsdomain.Registries{
		settings.AddDetectedRegistries(knownConnections, nil, fixedDetection{}),
		settings.AddDetectedRegistries(knownConnections, detectionTypes{}, nil),
	} {
		if ids, ok := registry(settingsdomain.RegistryPendingDetections); !ok || len(ids) != 0 {
			t.Errorf("pending detections = %v, %t", ids, ok)
		}
	}
	settings.AddDetectedConnectionIDs(nil, fixedDetection{})
	values := settingsdomain.Values{}
	settings.AddDetectedConnectionIDs(values, nil)
	if len(values) != 0 {
		t.Errorf("values without detections = %v", values)
	}
	registry := settings.AddOtherTargetsRegistry(knownConnections, func() []string { return []string{rowsPluginID} })
	if ids, ok := registry(settingsdomain.RegistryPluginsOfOtherTargets); !ok || len(ids) != 1 || ids[0] != rowsPluginID {
		t.Errorf("other targets = %v, %t", ids, ok)
	}
	if ids, ok := registry(settingsdomain.RegistryConnections); !ok || len(ids) != 2 {
		t.Errorf("connections = %v, %t", ids, ok)
	}
}

const rowsFile = `{
	"connections": [
		{"id":"c1f0a9e20","type":"md.numen.connections.llm/openrouter","name":"OpenRouter","revision":1},
		{"id":"c77b01d40","type":"md.numen.connections.llm/openai-compatible","name":"Ollama","revision":1}
	],
	"md.numen.tools.proofreading": {"connections": %s}
}`

func openRows(t *testing.T, rows string) settings.File {
	t.Helper()
	cfg, err := openAt(write(t, fmt.Sprintf(rowsFile, rows)))
	if err != nil {
		t.Fatal(err)
	}
	settings.NewCheck(declaredWithRows, nil).DropInvalid(&cfg)
	return cfg
}

func listRowsInForce(t *testing.T, cfg settings.File) []map[string]any {
	t.Helper()
	got, _ := settings.NewValues(&cfg).GetValue(rowsPluginID, "connections")
	list, isList := got.([]any)
	if !isList {
		t.Fatalf("the rows in force are %v, want a list", got)
	}
	rows := make([]map[string]any, 0, len(list))
	for _, one := range list {
		row, isRow := one.(map[string]any)
		if !isRow {
			t.Fatalf("a row in force is %v, want an object", one)
		}
		rows = append(rows, row)
	}
	return rows
}

func TestOnlyTheRowsThatFailOnReadAreLeftOutWithANotice(t *testing.T) {
	t.Parallel()
	cfg := openRows(t, `[
		{"connection":"c1f0a9e20","model":"a"},
		{"connection":"c00000000","model":"b"},
		{"connection":"c1f0a9e20","model":"a"},
		{"connection":"c77b01d40","model":"c","temperature":1},
		{"connection":"c77b01d40","model":"d"}
	]`)

	rows := listRowsInForce(t, cfg)
	if len(rows) != 2 {
		t.Fatalf("rows in force = %v, want the first and the last", rows)
	}
	if rows[0]["model"] != "a" || rows[1]["model"] != "d" {
		t.Errorf("rows in force = %v", rows)
	}
	if !hasNotice(cfg.Header.Notices, rowsPluginID, "connections", "c00000000") {
		t.Errorf("no notice names the row of the missing connection: %q", cfg.Header.Notices)
	}
	if len(cfg.Header.Notices) != 3 {
		t.Errorf("notices = %q, want one for each of the 3 rows left out", cfg.Header.Notices)
	}
}

func TestConnectionFilteringContinuesAfterUnrelatedAndAbsentSettings(t *testing.T) {
	t.Parallel()
	cfg, err := openAt(write(t, fmt.Sprintf(rowsFile, `[
		{"connection":"c00000000","model":"missing"},
		{"connection":"c1f0a9e20","model":"available"}
	]`)))
	if err != nil {
		t.Fatal(err)
	}
	declared := func(owner string) ([]manifest.Setting, bool) {
		if owner != rowsPluginID {
			return declaredSettings(owner)
		}
		return []manifest.Setting{
			{Key: "label", Type: "string", Title: "Label"},
			{Key: "optional", Type: "connections", Title: "Optional", Operations: []string{"llm.embed"}},
			{Key: "connections", Type: "connections", Title: "Connections", Operations: []string{"llm.complete"}},
		}, true
	}
	settings.NewCheck(declared, nil).DropInvalid(&cfg)
	rows := listRowsInForce(t, cfg)
	if len(rows) != 1 || rows[0]["model"] != "available" {
		t.Errorf("rows = %v, want only the available model", rows)
	}
	if !hasNotice(cfg.Header.Notices, rowsPluginID+".connections", "row 1") {
		t.Errorf("notices = %v, want the missing connection at row 1", cfg.Header.Notices)
	}
}

func TestRowsBeyondMaxAreLeftOutOnRead(t *testing.T) {
	t.Parallel()
	cfg := openRows(t, `[
		{"connection":"c1f0a9e20","model":"a"},
		{"connection":"c1f0a9e20","model":"b"},
		{"connection":"c1f0a9e20","model":"c"}
	]`)

	if rows := listRowsInForce(t, cfg); len(rows) != 2 {
		t.Errorf("rows in force = %v, want the first 2", rows)
	}
}

func TestAValueThatIsNoListIsLeftOutWholeOnRead(t *testing.T) {
	t.Parallel()
	cfg := openRows(t, `"c1f0a9e20"`)

	if got, found := settings.NewValues(&cfg).GetValue(rowsPluginID, "connections"); found {
		t.Errorf("a text is in force as %v", got)
	}
	if !hasNotice(cfg.Header.Notices, rowsPluginID, "connections") {
		t.Errorf("notices = %q", cfg.Header.Notices)
	}
}

func TestRowsOfConnectionsThatExistProduceNoNotice(t *testing.T) {
	t.Parallel()
	cfg := openRows(t, `[{"connection":"c1f0a9e20","model":"a"},{"connection":"c77b01d40","model":"b","reasoning":"low"}]`)

	if len(cfg.Header.Notices) != 0 {
		t.Errorf("notices = %q", cfg.Header.Notices)
	}
}

// detectionTypes are the types of the agents plugin: kite answered, heron has not.
type detectionTypes struct{}

func (detectionTypes) ListTypes() []connection.Type {
	return []connection.Type{
		{PluginID: "org.example.agents", IsAvailable: true, Declaration: manifest.ConnectionType{ID: "kite", Title: "Kite"}},
		{PluginID: "org.example.agents", IsAvailable: true, Declaration: manifest.ConnectionType{ID: "heron", Title: "Heron"}},
	}
}

func (detectionTypes) GetType(string) (connection.Type, bool) { return connection.Type{}, false }

func listConnectionsWithDetected(name string) ([]string, bool) {
	return settings.AddDetectedRegistries(knownConnections, detectionTypes{}, fixedDetection{})(name)
}

func TestTheIDsOfTheDetectedConnectionsAreAddedToTheValuesAWindowFollows(t *testing.T) {
	t.Parallel()
	values := settingsdomain.Values{}

	settings.AddDetectedConnectionIDs(values, fixedDetection{})

	if got := values[settingsdomain.DetectedConnectionsKey]; got != `["`+kiteAgentID+`"]` {
		t.Errorf("values = %v, want the id of Kite agent", values)
	}
}

func TestARowOfADetectedConnectionIsAcceptedOnWrite(t *testing.T) {
	t.Parallel()
	for _, id := range []string{kiteAgentID, heronAgentID} {
		var value any
		if err := json.Unmarshal([]byte(`[{"connection":"`+id+`","model":"m"}]`), &value); err != nil {
			t.Fatal(err)
		}

		err := settingsdomain.CheckValue(declaredWithRows, listConnectionsWithDetected, []string{rowsPluginID, "connections"}, value)

		if err != nil {
			t.Errorf("%s: err = %v, want none", id, err)
		}
	}
}

func TestARowOfADetectedConnectionStaysInForceOnRead(t *testing.T) {
	t.Parallel()
	path := write(t, fmt.Sprintf(rowsFile, `[
		{"connection":"`+kiteAgentID+`","model":"m"},
		{"connection":"`+wrenAgentID+`","model":"m"}
	]`))
	store := settings.NewStore(settings.NewFiles(), func() (string, error) { return path, nil }, declaredWithRows, listConnectionsWithDetected)

	cfg, err := store.ReadCheckedFile()
	if err != nil {
		t.Fatal(err)
	}

	rows := listRowsInForce(t, cfg)
	if len(rows) != 1 || rows[0]["connection"] != kiteAgentID {
		t.Errorf("rows in force = %v, want the row of Kite agent only", rows)
	}
	if !hasNotice(cfg.Header.Notices, rowsPluginID, "connections", wrenAgentID) {
		t.Errorf("no notice names the row of the connection that is not detected: %q", cfg.Header.Notices)
	}
}
