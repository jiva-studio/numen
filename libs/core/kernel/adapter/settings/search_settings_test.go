package settings_test

import (
	"fmt"
	"reflect"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/settings"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/connection"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	settingsdomain "github.com/jiva-studio/numen/libs/core/kernel/domain/settings"
	usecases "github.com/jiva-studio/numen/libs/core/kernel/usecase/connection"
	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
	"github.com/jiva-studio/numen/libs/shared/rerank"
)

const (
	searchWorkID = "c1f0a9e20"
	searchFile   = `{
	"connections": [
		{"id":"c1f0a9e20","type":"md.numen.connections.llm/openrouter","name":"OpenRouter","revision":1}
	],
	"app": {"search": %s}
}`
)

type fixedSearchConnections []connection.Connection

func (c fixedSearchConnections) ListConnections() ([]connection.Connection, error) { return c, nil }

func (c fixedSearchConnections) ChangeConnections(func([]connection.Connection) ([]connection.Connection, error)) error {
	return nil
}

func openSearch(t *testing.T, search string) (settings.File, *settings.Store) {
	t.Helper()
	path := write(t, fmt.Sprintf(searchFile, search))
	cfg, err := openAt(path)
	if err != nil {
		t.Fatal(err)
	}
	settings.NewCheck(declaredSettings, installedThemes).DropInvalid(&cfg)
	store := settings.NewStore(settings.NewFiles(), func() (string, error) { return path, nil }, declaredSettings, installedThemes)
	return cfg, store
}

func newSearchRows(store *settings.Store, writes *[]settingsdomain.Setting) *usecases.ConnectionRows {
	return usecases.NewConnectionRows(usecases.ConnectionRowsSource{
		Connections: fixedSearchConnections{{ID: searchWorkID, Name: "OpenRouter"}},
		Detected:    fixedDetection{},
		ListPlugins: func() []plugin.Info { return nil },
		Declared: func(owner string) ([]manifest.Setting, bool) {
			if settingsdomain.IsAppOwner(owner) {
				return settings.GetAppDeclaration(), true
			}
			return declaredSettings(owner)
		},
		ReadStored: store.ReadUncheckedValues,
		Write: func(entries []settingsdomain.Setting) error {
			*writes = append(*writes, entries...)
			return nil
		},
		Codec: settings.JSONCodec{},
	})
}

func TestTheRerankingRowsOfTheShellAreReadAndARowOfAMissingConnectionIsDropped(t *testing.T) {
	cfg, store := openSearch(t, `{"reranking":[{"connection":"c1f0a9e20","model":"mongodb/rerank-3"},{"connection":"c00000000","model":"x"}]}`)

	if !hasNotice(cfg.Header.Notices, "search.reranking", "row 2") {
		t.Errorf("the notices are %q, want one for the second row", cfg.Header.Notices)
	}
	var writes []settingsdomain.Setting
	rows := newSearchRows(store, &writes)
	setting, err := rows.ReadRowSetting(settingsdomain.AppOwner, rerank.Operation)
	if err != nil {
		t.Fatal(err)
	}
	want := []connection.Row{{ConnectionID: searchWorkID, Options: map[string]string{"model": "mongodb/rerank-3"}}}
	if !reflect.DeepEqual(setting.Rows, want) || setting.IsDiscovering || !setting.IsDetectedOnly {
		t.Errorf("the rows of the shell are %+v, want %+v, detected only and without general discovery", setting, want)
	}
	if other, err := rows.ReadRowSetting(settingsdomain.AppOwner, "llm.embed"); err != nil || len(other.Rows) != 0 {
		t.Errorf("the shell has rows %v for llm.embed, %v", other.Rows, err)
	}
}

func TestTheShellIsAUseOfItsRerankingConnectionAndDeletingTheConnectionRemovesItsRow(t *testing.T) {
	_, store := openSearch(t, `{"reranking":[{"connection":"c1f0a9e20","model":"mongodb/rerank-3"}]}`)
	var writes []settingsdomain.Setting
	rows := newSearchRows(store, &writes)

	uses, err := rows.ListUses(searchWorkID)
	if err != nil {
		t.Fatal(err)
	}
	if len(uses) == 0 || uses[0].PluginID != settingsdomain.AppOwner || uses[0].PluginName != "Numen" {
		t.Errorf("uses %+v, want the shell first", uses)
	}

	if err := rows.RemoveRows(searchWorkID); err != nil {
		t.Fatal(err)
	}
	if len(writes) == 0 || !reflect.DeepEqual(writes[0], settingsdomain.Setting{Path: []string{"app", "search", "reranking"}, JSON: "[]"}) {
		t.Errorf("writes %+v, want the rows of the shell without the connection", writes)
	}
}

func TestAWindowOutOfItsBoundsIsRefusedAndTheDefaultApplies(t *testing.T) {
	for _, window := range []string{"0", "501"} {
		cfg, _ := openSearch(t, `{"rerankWindow":`+window+`,"defaultLimit":30}`)
		limits, stages := cfg.Search.GetLimits()
		if stages.RerankWindow != 60 {
			t.Errorf("a window of %s leaves %d in force, want the default 60", window, stages.RerankWindow)
		}
		if !hasNotice(cfg.Header.Notices, "search.rerankWindow") {
			t.Errorf("a window of %s gives the notices %q", window, cfg.Header.Notices)
		}
		if limits.DefaultLimit != 30 {
			t.Errorf("the default limit in force is %d, want 30", limits.DefaultLimit)
		}
	}
}
