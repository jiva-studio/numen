package settings_test

import (
	"os"
	"reflect"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/settings"
	"github.com/jiva-studio/numen/libs/plugin/catalog/manifestjson"
)

func TestReadingTheSettingsDecodesNoDeclaration(t *testing.T) {
	embedded, err := os.ReadFile("app.json")
	if err != nil {
		t.Fatal(err)
	}
	decode := testing.AllocsPerRun(5, func() {
		if _, _, err := manifestjson.DecodeSettings(embedded); err != nil {
			t.Fatal(err)
		}
	})
	path := write(t, `{"app": {"appearance": {"mode": "dark"}}}`)
	store := settings.NewStore(settings.NewFiles(), func() (string, error) { return path, nil }, nil, nil)

	read := testing.AllocsPerRun(5, func() {
		if _, err := store.ReadCheckedFile(); err != nil {
			t.Fatal(err)
		}
	})

	if read >= decode {
		t.Errorf("one read of the settings allocates %.0f times and one decoding of the declaration %.0f times, want fewer for the read", read, decode)
	}
}

func TestACallerCannotChangeTheSharedDeclaration(t *testing.T) {
	t.Parallel()
	declaration := settings.NewAppDeclaration()
	fresh := settings.NewAppDeclaration()

	listed, groups := declaration.GetAppDeclaration(), declaration.GetAppSettingGroups()
	for i := range listed {
		if listed[i].Min != nil {
			*listed[i].Min = -1
		}
		clear(listed[i].Options)
	}
	clear(listed)
	clear(groups)
	file := declaration.CreateDefaultFile()
	file.Sections["naming"]["syncTitleAndFilename"] = false
	clear(file.Sections["editor"])

	if got, want := declaration.GetAppDeclaration(), fresh.GetAppDeclaration(); !reflect.DeepEqual(got, want) {
		t.Errorf("the settings of the declaration changed with a list it returned")
	}
	if got, want := declaration.GetAppSettingGroups(), fresh.GetAppSettingGroups(); !reflect.DeepEqual(got, want) {
		t.Errorf("the groups are %v after a change of a list it returned, want %v", got, want)
	}
	if got, want := declaration.CreateDefaultFile(), fresh.CreateDefaultFile(); !reflect.DeepEqual(got, want) {
		t.Errorf("the default file changed with a file it created")
	}
}
