package connection_test

import (
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"

	connectiondomain "github.com/jiva-studio/numen/libs/core/kernel/domain/connection"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	settingsdomain "github.com/jiva-studio/numen/libs/core/kernel/domain/settings"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/connection"
	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
)

const (
	rowsEmbeddingsID   = "md.numen.engines.embeddings"
	rowsProofreadingID = "md.numen.tools.proofreading"
	rowsWorkID         = "c1f0a9e20"
	rowsHomeID         = "c77b01d40"
	rowsKiteAgentID    = "org.example.agents/kite/Kite agent"
	rowsHeronTypeID    = "org.example.agents/heron"
	rowsHeronAgentID   = rowsHeronTypeID + "/Heron agent"
	rowsWrenAgentID    = "org.example.gone/wren/Wren agent"
)

type rowsJSONCodec struct{}

type failingRowsCodec struct{ rowsJSONCodec }

func (failingRowsCodec) Encode(any) (string, error) { return "", errDisk }

func TestConnectionRowsPropagateStorageErrors(t *testing.T) {
	source := connection.ConnectionRowsSource{
		Declared:    declaredRowsForTest,
		ReadStored:  func() (map[string]map[string]any, error) { return nil, errDisk },
		ListPlugins: func() []plugin.Info { return newRowsWorld().plugins },
	}
	rows := connection.NewConnectionRows(source)
	if _, err := rows.ReadRowSetting(settingsdomain.AppOwner, "search.rerank"); !errors.Is(err, errDisk) {
		t.Errorf("ReadRowSetting = %v, want storage error", err)
	}
	if _, err := rows.ListUses(rowsWorkID); !errors.Is(err, errDisk) {
		t.Errorf("ListUses = %v, want storage error", err)
	}
	if err := rows.RemoveRows(rowsWorkID); !errors.Is(err, errDisk) {
		t.Errorf("RemoveRows = %v, want storage error", err)
	}
}

func TestRemoveRowsPropagatesEncodingErrors(t *testing.T) {
	for owner, key := range map[string]string{settingsdomain.AppOwner: "search.reranking", rowsEmbeddingsID: "connections"} {
		t.Run(owner, func(t *testing.T) {
			stored := map[string]map[string]any{
				owner: {key: []any{map[string]any{settingsdomain.RowConnectionKey: rowsWorkID}}},
			}
			rows := connection.NewConnectionRows(connection.ConnectionRowsSource{
				Declared:   declaredRowsForTest,
				Codec:      failingRowsCodec{},
				ReadStored: func() (map[string]map[string]any, error) { return stored, nil },
				Write: func([]settingsdomain.Setting) error {
					t.Fatal("write after encoding error")
					return nil
				},
			})
			if err := rows.RemoveRows(rowsWorkID); !errors.Is(err, errDisk) {
				t.Errorf("RemoveRows = %v, want encoding error", err)
			}
		})
	}
}

func TestReadRowSettingIgnoresInvalidPluginValues(t *testing.T) {
	for _, value := range []string{"", "{", "null", `[{"connection":"` + rowsWorkID + `"},7]`} {
		world := newRowsWorld()
		world.plugins[0].Settings[1].ValueJSON = value
		rows, err := readWorldRows(world, rowsEmbeddingsID, "llm.embed")
		if err != nil || len(rows) != 0 {
			t.Errorf("rows for %q = %v, %v, want none", value, rows, err)
		}
	}
}

func TestReadRowSettingPropagatesRepositoryError(t *testing.T) {
	rows := connection.NewConnectionRows(connection.ConnectionRowsSource{
		Connections: &memoryRepository{failRead: errDisk},
		ListPlugins: func() []plugin.Info { return newRowsWorld().plugins },
		Codec:       rowsJSONCodec{},
	})
	if _, err := rows.ReadRowSetting(rowsEmbeddingsID, "llm.embed"); !errors.Is(err, errDisk) {
		t.Errorf("ReadRowSetting = %v, want repository error", err)
	}
}

func (rowsJSONCodec) Decode(text string) (any, error) {
	var value any
	if err := json.Unmarshal([]byte(text), &value); err != nil {
		return nil, err
	}
	return value, nil
}

func (rowsJSONCodec) Encode(value any) (string, error) {
	encoded, err := json.Marshal(value)
	if err != nil {
		return "", err
	}
	return string(encoded), nil
}

type fixedRowsConnections []connectiondomain.Connection

func (c fixedRowsConnections) ListConnections() ([]connectiondomain.Connection, error) {
	return c, nil
}

func (c fixedRowsConnections) ChangeConnections(func([]connectiondomain.Connection) ([]connectiondomain.Connection, error)) error {
	return errors.New("not used")
}

type fixedRowsDetection struct{}

func (fixedRowsDetection) ListDetected() []connectiondomain.Connection {
	return []connectiondomain.Connection{{ID: rowsKiteAgentID, TypeID: "org.example.agents/kite", Name: "Kite agent"}}
}

func (fixedRowsDetection) IsPending(typeID string) bool { return typeID == rowsHeronTypeID }

func (fixedRowsDetection) Detect(string) {}

func (fixedRowsDetection) Refresh() {}

func (fixedRowsDetection) WatchChanges() (<-chan struct{}, func()) { return nil, func() {} }

func makeRowsSetting(key, operation string, isShown bool, value string) plugin.Setting {
	return plugin.Setting{Key: key, Type: manifest.SettingTypeConnections, Operations: []string{operation}, IsShown: isShown, ValueJSON: value}
}

func makeRowsPlugin(id, name string, rows ...plugin.Setting) plugin.Info {
	return plugin.Info{ID: id, Name: name, Settings: append([]plugin.Setting{{Key: "label", Type: "string"}}, rows...)}
}

func declaredRowsForTest(owner string) ([]manifest.Setting, bool) {
	switch owner {
	case settingsdomain.AppOwner:
		return []manifest.Setting{{Key: "search.reranking", Type: manifest.SettingTypeConnections, Operations: []string{"search.rerank"}}}, true
	case rowsEmbeddingsID:
		return []manifest.Setting{
			{Key: "source", Type: "string"},
			{Key: "connections", Type: manifest.SettingTypeConnections, Operations: []string{"llm.embed"}},
		}, true
	case rowsProofreadingID:
		return []manifest.Setting{
			{Key: "label", Type: "string"},
			{Key: "connections", Type: manifest.SettingTypeConnections, Operations: []string{"llm.complete"}},
		}, true
	default:
		return nil, false
	}
}

type rowsWorld struct {
	plugins   []plugin.Info
	stored    map[string]map[string]any
	writes    []settingsdomain.Setting
	failWrite error
}

func (w *rowsWorld) rows() *connection.ConnectionRows {
	return connection.NewConnectionRows(connection.ConnectionRowsSource{
		Connections: fixedRowsConnections{{ID: rowsWorkID, Name: "Work"}, {ID: rowsHomeID, Name: "Ollama"}},
		Detected:    fixedRowsDetection{},
		ListPlugins: func() []plugin.Info { return w.plugins },
		Declared:    declaredRowsForTest,
		ReadStored:  func() (map[string]map[string]any, error) { return w.stored, nil },
		Write: func(entries []settingsdomain.Setting) error {
			w.writes = append(w.writes, entries...)
			return w.failWrite
		},
		Codec: rowsJSONCodec{},
	})
}

func newRowsWorld() *rowsWorld {
	return &rowsWorld{plugins: []plugin.Info{
		makeRowsPlugin(rowsEmbeddingsID, "Embeddings",
			makeRowsSetting("connections", "llm.embed", true, `[{"connection":"`+rowsWorkID+`","model":"text-embedding-3-small"}]`)),
		makeRowsPlugin(rowsProofreadingID, "Proofreading",
			makeRowsSetting("connections", "llm.complete", true,
				`[{"connection":"`+rowsWorkID+`","model":"google/gemini-2.5-flash","reasoning":"low"},{"connection":"`+rowsHomeID+`","model":"qwen2.5:14b"}]`)),
	}}
}

func readWorldRows(world *rowsWorld, pluginID, operation string) ([]connectiondomain.Row, error) {
	setting, err := world.rows().ReadRowSetting(pluginID, operation)
	return setting.Rows, err
}

func TestReadRowSettingReturnsTheRowsOfThePluginInTheOrderOfUse(t *testing.T) {
	world := newRowsWorld()

	rows, err := readWorldRows(world, rowsProofreadingID, "llm.complete")
	if err != nil {
		t.Fatal(err)
	}
	want := []connectiondomain.Row{
		{ConnectionID: rowsWorkID, Options: map[string]string{"model": "google/gemini-2.5-flash", "reasoning": "low"}},
		{ConnectionID: rowsHomeID, Options: map[string]string{"model": "qwen2.5:14b"}},
	}
	if !reflect.DeepEqual(rows, want) {
		t.Errorf("rows = %v, want %v", rows, want)
	}
}

func TestReadRowSettingAnswersOnlyForTheOperationOfTheSetting(t *testing.T) {
	world := newRowsWorld()

	rows, err := readWorldRows(world, rowsProofreadingID, "llm.embed")
	if err != nil || len(rows) != 0 {
		t.Errorf("rows = %v, %v, want none", rows, err)
	}
}

func TestReadRowSettingAnswersNothingForAPluginThatHasNoSuchSetting(t *testing.T) {
	world := newRowsWorld()

	rows, err := readWorldRows(world, "md.numen.nobody", "llm.complete")
	if err != nil || len(rows) != 0 {
		t.Errorf("rows = %v, %v, want none", rows, err)
	}
}

func TestReadRowSettingReturnsNoRowForAHiddenSetting(t *testing.T) {
	world := newRowsWorld()
	world.plugins[0] = makeRowsPlugin(rowsEmbeddingsID, "Embeddings",
		makeRowsSetting("connections", "llm.embed", false, `[{"connection":"`+rowsWorkID+`","model":"m"}]`))

	rows, err := readWorldRows(world, rowsEmbeddingsID, "llm.embed")
	if err != nil || len(rows) != 0 {
		t.Errorf("rows = %v, %v, want none", rows, err)
	}
}

func TestReadRowSettingReturnsOnlyRowsOfExistingConnections(t *testing.T) {
	world := newRowsWorld()
	world.plugins[1] = makeRowsPlugin(rowsProofreadingID, "Proofreading", makeRowsSetting("connections", "llm.complete", true,
		`[{"connection":"c00000000","model":"a"},{"connection":"`+rowsHomeID+`","model":"b"}]`))

	rows, err := readWorldRows(world, rowsProofreadingID, "llm.complete")
	if err != nil || len(rows) != 1 || rows[0].ConnectionID != rowsHomeID {
		t.Errorf("rows = %v, %v, want the row of the connection that exists", rows, err)
	}
}

func TestReadRowSettingKeepsTheRowsOfADetectedConnectionAndOfATypeNotAnsweredYet(t *testing.T) {
	world := newRowsWorld()
	world.plugins[1] = makeRowsPlugin(rowsProofreadingID, "Proofreading", makeRowsSetting("connections", "llm.complete", true,
		`[{"connection":"`+rowsWrenAgentID+`"},{"connection":"`+rowsKiteAgentID+`","model":"kite-small"},{"connection":"`+rowsHeronAgentID+`"}]`))

	rows, err := readWorldRows(world, rowsProofreadingID, "llm.complete")
	if err != nil || len(rows) != 2 || rows[0].ConnectionID != rowsKiteAgentID || rows[0].Options["model"] != "kite-small" || rows[1].ConnectionID != rowsHeronAgentID {
		t.Errorf("rows = %v, %v, want the rows of Kite agent and Heron agent", rows, err)
	}
}

func TestReadRowSettingIgnoresAValueThatIsNoListOfRows(t *testing.T) {
	world := newRowsWorld()
	world.plugins[1] = makeRowsPlugin(rowsProofreadingID, "Proofreading", makeRowsSetting("connections", "llm.complete", true, `"c1f0a9e20"`))

	rows, err := readWorldRows(world, rowsProofreadingID, "llm.complete")
	if err != nil || len(rows) != 0 {
		t.Errorf("rows = %v, %v, want none", rows, err)
	}
}

func TestListUsesNamesEachSettingOfRowsThatNamesTheConnection(t *testing.T) {
	world := newRowsWorld()

	uses, err := world.rows().ListUses(rowsWorkID)
	if err != nil {
		t.Fatal(err)
	}
	want := []connectiondomain.Use{
		{PluginID: rowsEmbeddingsID, PluginName: "Embeddings", Operations: []string{"llm.embed"}},
		{PluginID: rowsProofreadingID, PluginName: "Proofreading", Operations: []string{"llm.complete"}},
	}
	if !reflect.DeepEqual(uses, want) {
		t.Errorf("uses = %v, want %v", uses, want)
	}
}

func TestListUsesNamesASettingOnceWhateverTheNumberOfItsRowsForTheConnection(t *testing.T) {
	world := newRowsWorld()
	world.plugins[1] = makeRowsPlugin(rowsProofreadingID, "Proofreading", makeRowsSetting("connections", "llm.complete", true,
		`[{"connection":"`+rowsHomeID+`","model":"a"},{"connection":"`+rowsHomeID+`","model":"b"}]`))

	uses, err := world.rows().ListUses(rowsHomeID)
	if err != nil || len(uses) != 1 {
		t.Errorf("uses = %v, %v, want one", uses, err)
	}
}

func TestListUsesReturnsNoUseForAHiddenSetting(t *testing.T) {
	world := newRowsWorld()
	world.plugins[0] = makeRowsPlugin(rowsEmbeddingsID, "Embeddings",
		makeRowsSetting("connections", "llm.embed", false, `[{"connection":"`+rowsWorkID+`","model":"m"}]`))

	uses, err := world.rows().ListUses(rowsWorkID)
	if err != nil || len(uses) != 1 || uses[0].PluginID != rowsProofreadingID {
		t.Errorf("uses = %v, %v, want only proofreading", uses, err)
	}
}

func TestRemoveRowsWritesEverySettingOfRowsWithoutTheRowsOfTheConnection(t *testing.T) {
	world := newRowsWorld()
	world.stored = map[string]map[string]any{
		rowsEmbeddingsID: {
			"connections": []any{map[string]any{"connection": rowsWorkID, "model": "text-embedding-3-small"}},
		},
		rowsProofreadingID: {
			"label": "x",
			"connections": []any{
				map[string]any{"connection": rowsWorkID, "model": "google/gemini-2.5-flash", "reasoning": "low"},
				map[string]any{"connection": rowsHomeID, "model": "qwen2.5:14b"},
				map[string]any{"connection": rowsWorkID, "model": "other"},
			},
		},
	}

	if err := world.rows().RemoveRows(rowsWorkID); err != nil {
		t.Fatal(err)
	}

	got := map[string]string{}
	for _, one := range world.writes {
		got[strings.Join(one.Path, ".")] = one.JSON
	}
	if len(got) != 2 {
		t.Fatalf("writes = %v, want the two settings that named the connection", world.writes)
	}
	if got[rowsEmbeddingsID+".connections"] != `[]` {
		t.Errorf("embeddings = %s", got[rowsEmbeddingsID+".connections"])
	}
	if got[rowsProofreadingID+".connections"] != `[{"connection":"c77b01d40","model":"qwen2.5:14b"}]` {
		t.Errorf("proofreading = %s", got[rowsProofreadingID+".connections"])
	}
}

func TestRemoveRowsWritesNothingWhenNoRowNamesTheConnection(t *testing.T) {
	world := newRowsWorld()
	world.stored = map[string]map[string]any{
		rowsProofreadingID: {
			"connections": []any{map[string]any{"connection": rowsHomeID, "model": "m"}},
		},
	}

	if err := world.rows().RemoveRows(rowsWorkID); err != nil {
		t.Fatal(err)
	}
	if len(world.writes) != 0 {
		t.Errorf("writes = %v", world.writes)
	}
}

func TestRemoveRowsReachesRowsOfASettingThatIsNotShown(t *testing.T) {
	world := newRowsWorld()
	world.stored = map[string]map[string]any{
		rowsEmbeddingsID: {
			"source":      "local",
			"connections": []any{map[string]any{"connection": rowsWorkID, "model": "m"}},
		},
	}
	world.plugins[0] = makeRowsPlugin(rowsEmbeddingsID, "Embeddings", makeRowsSetting("connections", "llm.embed", false, ""))

	if err := world.rows().RemoveRows(rowsWorkID); err != nil {
		t.Fatal(err)
	}
	if len(world.writes) != 1 || world.writes[0].JSON != `[]` {
		t.Errorf("writes = %v, want the rows of the hidden setting emptied", world.writes)
	}
}

func TestRemoveRowsReportsAWriteThatFails(t *testing.T) {
	world := newRowsWorld()
	world.stored = map[string]map[string]any{
		rowsProofreadingID: {
			"connections": []any{map[string]any{"connection": rowsWorkID, "model": "m"}},
		},
	}
	world.failWrite = errors.New("the disk is full")

	err := world.rows().RemoveRows(rowsWorkID)
	if !errors.Is(err, world.failWrite) {
		t.Errorf("err = %v, want the failure to write", err)
	}
}

func TestReadRowSettingReturnsWhetherTheSettingDiscovers(t *testing.T) {
	world := newRowsWorld()
	discovering := makeRowsSetting("connections", "acp.task", true, "")
	discovering.IsDiscovering = true
	world.plugins = append(world.plugins, makeRowsPlugin("md.numen.views.agent.chat", "Agent Chat", discovering))

	setting, err := world.rows().ReadRowSetting("md.numen.views.agent.chat", "acp.task")
	if err != nil || !setting.IsDiscovering || len(setting.Rows) != 0 {
		t.Errorf("setting = %+v, %v, want no row and discovery", setting, err)
	}
}

func TestReadRowSettingDoesNotDiscoverForAHiddenSetting(t *testing.T) {
	world := newRowsWorld()
	hidden := makeRowsSetting("connections", "acp.task", false, "")
	hidden.IsDiscovering = true
	world.plugins = append(world.plugins, makeRowsPlugin("md.numen.views.agent.chat", "Agent Chat", hidden))

	setting, err := world.rows().ReadRowSetting("md.numen.views.agent.chat", "acp.task")
	if err != nil || setting.IsDiscovering {
		t.Errorf("setting = %+v, %v, want no discovery", setting, err)
	}
}

func TestReadRowSettingDoesNotDiscoverForAPluginWithNoSettingForTheOperation(t *testing.T) {
	world := newRowsWorld()
	lantern := makeRowsPlugin("md.numen.agents.lantern", "Lantern agent")
	lantern.Permissions = []string{manifest.FormatConnectionsUse("llm.chat")}
	world.plugins = append(world.plugins, lantern)

	setting, err := world.rows().ReadRowSetting("md.numen.agents.lantern", "llm.chat")
	if err != nil || setting.IsDiscovering || len(setting.Rows) != 0 {
		t.Errorf("setting = %+v, %v, want no row and no discovery", setting, err)
	}
}

func TestReadRowSettingOfTheShellUsesTheDetectedConnectionsForAnOperationWithNoSetting(t *testing.T) {
	setting, err := newRowsWorld().rows().ReadRowSetting(settingsdomain.AppOwner, "acp.task")
	if err != nil || len(setting.Rows) != 0 || setting.IsDiscovering || !setting.IsDetectedOnly {
		t.Errorf("setting = %+v, %v, want no row and the detected connections", setting, err)
	}
}

func TestAppRowsReadListUsesAndRemove(t *testing.T) {
	world := newRowsWorld()
	world.stored = map[string]map[string]any{
		settingsdomain.AppOwner: {
			"search.reranking": []any{
				map[string]any{"connection": rowsWorkID, "model": "mongodb/rerank-3"},
				map[string]any{"connection": "c00000000", "model": "missing"},
			},
		},
	}

	setting, err := world.rows().ReadRowSetting(settingsdomain.AppOwner, "search.rerank")
	if err != nil {
		t.Fatal(err)
	}
	want := []connectiondomain.Row{{ConnectionID: rowsWorkID, Options: map[string]string{"model": "mongodb/rerank-3"}}}
	if !reflect.DeepEqual(setting.Rows, want) || setting.IsDiscovering || !setting.IsDetectedOnly {
		t.Errorf("setting = %+v, want %+v detected-only", setting, want)
	}

	uses, err := world.rows().ListUses(rowsWorkID)
	if err != nil {
		t.Fatal(err)
	}
	if len(uses) == 0 || uses[0].PluginID != settingsdomain.AppOwner || uses[0].PluginName != "Numen" {
		t.Errorf("uses = %+v, want app owner first", uses)
	}

	if err := world.rows().RemoveRows(rowsWorkID); err != nil {
		t.Fatal(err)
	}
	if len(world.writes) != 1 || !reflect.DeepEqual(world.writes[0], settingsdomain.Setting{
		Path: []string{"app", "search", "reranking"}, JSON: `[{"connection":"c00000000","model":"missing"}]`,
	}) {
		t.Errorf("writes = %+v, want app search.reranking without workID", world.writes)
	}
}
