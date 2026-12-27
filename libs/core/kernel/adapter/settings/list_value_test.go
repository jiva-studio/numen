package settings_test

import (
	"errors"
	"reflect"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/settings"
	settingsdomain "github.com/jiva-studio/numen/libs/core/kernel/domain/settings"
	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
)

const listPluginID = "md.numen.views.todos"

func getListSettings() []manifest.Setting {
	return []manifest.Setting{
		{Key: "ignoredFolders", Type: manifest.SettingTypeList, Title: "Ignored folders", Default: []any{"templates"}},
		{Key: "label", Type: "string", Title: "Label"},
	}
}

func declaredWithList(owner string) ([]manifest.Setting, bool) {
	switch owner {
	case settingsdomain.AppOwner:
		return settings.NewAppDeclaration().GetAppDeclaration(), true
	case listPluginID:
		return getListSettings(), true
	}
	return nil, false
}

func checkList(value any) error {
	return settingsdomain.CheckValue(declaredWithList, nil, []string{listPluginID, "ignoredFolders"}, value)
}

func openList(t *testing.T, body string) settings.File {
	t.Helper()
	cfg, err := openAt(write(t, body))
	if err != nil {
		t.Fatalf("the file was refused: %v", err)
	}
	settings.NewCheck(declaredWithList, nil).DropInvalid(&cfg)
	return cfg
}

func TestAListOfStringsSavedToAListSettingIsReadBackAsTheSameList(t *testing.T) {
	t.Parallel()
	written := []any{"templates", "archive/old"}
	if err := checkList(written); err != nil {
		t.Fatalf("the list was refused: %v", err)
	}
	path := write(t, `{}`)
	if err := settings.NewFiles().Save(path, newDocument(), settings.Setting{At: []string{listPluginID, "ignoredFolders"}, Written: written}); err != nil {
		t.Fatal(err)
	}

	cfg, err := openAt(path)
	if err != nil {
		t.Fatalf("the file was refused: %v", err)
	}
	settings.NewCheck(declaredWithList, nil).DropInvalid(&cfg)

	got, found := settings.NewValues(&cfg).GetValue(listPluginID, "ignoredFolders")
	if !found || !reflect.DeepEqual(got, written) {
		t.Errorf("the list read back is %#v, %v, want %#v", got, found, written)
	}
	if len(cfg.Header.Notices) != 0 {
		t.Errorf("the notices are %q, want none", cfg.Header.Notices)
	}
}

func TestAnEmptyListIsSavedToAListSetting(t *testing.T) {
	t.Parallel()
	if err := checkList([]any{}); err != nil {
		t.Fatalf("the empty list was refused: %v", err)
	}

	cfg := openList(t, `{"`+listPluginID+`":{"ignoredFolders":[]}}`)

	got, found := settings.NewValues(&cfg).GetValue(listPluginID, "ignoredFolders")
	if !found || !reflect.DeepEqual(got, []any{}) {
		t.Errorf("the list read back is %#v, %v, want an empty list", got, found)
	}
}

func TestAStringForAListSettingIsRefusedAsTheWrongType(t *testing.T) {
	t.Parallel()
	err := checkList("templates,archive")

	if !errors.Is(err, settingsdomain.ErrWrongType) {
		t.Errorf("a string for a list gave %v, want ErrWrongType", err)
	}
}

func TestAListWithANumberForAListSettingIsRefusedAsTheWrongType(t *testing.T) {
	t.Parallel()
	err := checkList([]any{"templates", 1.0})

	if !errors.Is(err, settingsdomain.ErrWrongType) {
		t.Errorf("a list holding a number gave %v, want ErrWrongType", err)
	}
}

func TestAListWithAnEmptyStringForAListSettingIsRefused(t *testing.T) {
	t.Parallel()
	for _, item := range []string{"", "  "} {
		err := checkList([]any{"templates", item})

		if !errors.Is(err, settingsdomain.ErrInvalidListItem) {
			t.Errorf("%q: err = %v, want ErrInvalidListItem", item, err)
		}
	}
}

func TestAListWithOneValueTwiceForAListSettingIsRefused(t *testing.T) {
	t.Parallel()
	err := checkList([]any{"templates", "archive", "templates"})

	if !errors.Is(err, settingsdomain.ErrInvalidListItem) {
		t.Errorf("err = %v, want ErrInvalidListItem", err)
	}
}

func TestAListSettingStoredAsAStringInTheFileIsReadAndIgnoredWithANotice(t *testing.T) {
	t.Parallel()
	cfg := openList(t, `{"`+listPluginID+`":{"ignoredFolders":"templates","label":"tasks"}}`)

	if got, found := settings.NewValues(&cfg).GetValue(listPluginID, "ignoredFolders"); found {
		t.Errorf("the string is in force as %#v", got)
	}
	if got, _ := settings.NewValues(&cfg).GetValue(listPluginID, "label"); got != "tasks" {
		t.Errorf("the label in force is %v, want the valid value of the same plugin", got)
	}
	if !hasNotice(cfg.Header.Notices, "ignoredFolders") {
		t.Errorf("the notices are %q", cfg.Header.Notices)
	}
	declared := manifest.Manifest{ID: listPluginID, Settings: getListSettings()}
	inForce := declared.Settings.Resolve(settings.NewValues(&cfg).GetOwner(listPluginID))
	if !reflect.DeepEqual(inForce["ignoredFolders"], []any{"templates"}) {
		t.Errorf("the value in force is %#v, want the default", inForce["ignoredFolders"])
	}
}
