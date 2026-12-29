package command_test

import (
	"context"
	"reflect"
	"strconv"
	"testing"
	"time"

	"connectrpc.com/connect"

	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"

	"github.com/jiva-studio/numen/libs/shared/note/domain"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/window/command"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/text"
)

func (v *versionItems) ListEveryVersion(context.Context, domain.Vault, string) ([]text.VersionItem, error) {
	return []text.VersionItem{
		{Version: "org.example.ears/ears", Kind: "transcript", IsLive: true},
		{Version: "org.example.viewer/edit-1", Kind: "transcript"},
	}, nil
}

func (v *versionItems) DeleteVersion(_ context.Context, _ domain.Vault, path string, version domain.TextVersionID) error {
	v.deleted = append(v.deleted, path+" "+string(version))
	return nil
}

func TestListVersionItems_OfDeleteTextIsEveryVersionOfTheFile(t *testing.T) {
	list := listVersionItems(t, newItemsHandler(&versionItems{}), "talks/a.mp3")

	var titles []string
	for _, one := range list.GetItems() {
		titles = append(titles, one.GetId()+" "+one.GetTitle())
	}
	want := []string{"org.example.ears/ears version.current", "org.example.viewer/edit-1 transcript"}
	if list.GetError() != v1.ErrorCode_ERROR_CODE_UNSPECIFIED || !reflect.DeepEqual(titles, want) {
		t.Errorf("got %v %v, want %v", list.GetError(), titles, want)
	}
}

func TestDeleteVersion_OfDeleteTextDeletesTheVersionPicked(t *testing.T) {
	items := &versionItems{}

	res, err := newItemsHandler(items).DeleteVersion(t.Context(), connect.NewRequest(&v1.DeleteVersionRequest{
		Path: "talks/a.mp3", VersionId: "org.example.viewer/edit-1",
	}))
	if err != nil {
		t.Fatal(err)
	}

	if res.Msg.GetError() != v1.ErrorCode_ERROR_CODE_UNSPECIFIED ||
		!reflect.DeepEqual(items.deleted, []string{"talks/a.mp3 org.example.viewer/edit-1"}) {
		t.Errorf("got %v, deleted %v", res.Msg.GetError(), items.deleted)
	}
}

func TestDeleteVersion_OfDeleteTextNeedsAnItem(t *testing.T) {
	items := &versionItems{}

	res, err := newItemsHandler(items).DeleteVersion(t.Context(), connect.NewRequest(&v1.DeleteVersionRequest{
		Path: "talks/a.mp3",
	}))
	if err != nil {
		t.Fatal(err)
	}

	if res.Msg.GetError() != v1.ErrorCode_ERROR_CODE_INVALID || len(items.deleted) != 0 {
		t.Errorf("got %v, deleted %v", res.Msg.GetError(), items.deleted)
	}
}

// namedVersions offers the versions of two plugins, one declaring the names of its kinds.
type namedVersions struct{ versionItems }

func (namedVersions) ListEveryVersion(context.Context, domain.Vault, string) ([]text.VersionItem, error) {
	made := time.Date(2026, time.November, 8, 10, 0, 0, 0, time.UTC)
	return []text.VersionItem{
		{Version: "org.example.ears/ears", PluginID: "org.example.ears", Kind: "transcript", IsLive: true, CreateTime: made},
		{Version: "org.example.viewer/edit-1", PluginID: "org.example.viewer", Kind: "edit", CreateTime: made},
	}, nil
}

type namingPlugins struct{ pluginCommands }

func (namingPlugins) GetParts(pluginID string) plugin.Parts {
	if pluginID != "org.example.ears" {
		return plugin.Parts{}
	}
	return plugin.Parts{Name: "Transcription", TextKinds: map[string]string{"transcript": "text.transcript"}}
}

func TestListVersionItems_OfDeleteTextNamesAVersionByItsDeclaredKindAndDetailsItsPluginAndDate(t *testing.T) {
	handler := newHandler(newUseCases(namingPlugins{}, namingPlugins{}, fileTypes{}, nil).withVersions(&namedVersions{}))

	list := listVersionItems(t, handler, "talks/a.mp3")

	type versionText struct {
		pluginID, title, detail string
		params                  map[string]string
	}
	var got []versionText
	for _, one := range list.GetItems() {
		got = append(got, versionText{one.GetPluginId(), one.GetTitle(), one.GetDetail(), one.GetParams()})
	}
	date := strconv.FormatInt(time.Date(2026, time.November, 8, 10, 0, 0, 0, time.UTC).UnixMilli(), 10)
	want := []versionText{
		{"org.example.ears", "version.current", "version.makerAndDate", map[string]string{"title": "text.transcript", "maker": "Transcription", "date": date}},
		{"org.example.viewer", "edit", "version.makerAndDate", map[string]string{"title": "edit", "maker": "org.example.viewer", "date": date}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func listVersionItems(t *testing.T, handler *command.Handler, path string) *v1.ListVersionItemsResponse {
	t.Helper()
	res, err := handler.ListVersionItems(t.Context(), connect.NewRequest(&v1.ListVersionItemsRequest{Path: path}))
	if err != nil {
		t.Fatal(err)
	}
	return res.Msg
}
