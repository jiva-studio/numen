package manifest_test

import (
	"reflect"
	"testing"

	. "github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
)

func createFilledSettings() Settings {
	createOptions := func() SettingOptions {
		return SettingOptions{{Value: "low", Dependencies: []string{"org.example.one"}}}
	}
	return Settings{
		{
			Key: "size", Default: map[string]any{"list": []any{"a", map[string]any{"b": "c"}}}, Options: createOptions(),
			Min: new(1.0), Max: new(2.0), Step: new(0.5),
			OptionsBy: &OptionsBy{Setting: "mode", Options: map[string]SettingOptions{"dark": createOptions()}},
			When:      &Condition{Setting: "mode", Is: []string{"dark"}}, Accept: []string{".json"}, Operations: []string{"llm.chat"},
		},
		{Key: "mode"},
	}
}

func TestACloneOfSettingsSharesNothingWithThem(t *testing.T) {
	settings := createFilledSettings()
	cloned := settings.Clone()
	if !reflect.DeepEqual(cloned, settings) {
		t.Fatalf("the clone is %+v, want %+v", cloned, settings)
	}

	overwrite(reflect.ValueOf(cloned))

	if want := createFilledSettings(); !reflect.DeepEqual(settings, want) {
		t.Errorf("the settings are %+v after a change of their clone, want %+v", settings, want)
	}
	if Settings(nil).Clone() != nil {
		t.Error("the clone of no settings is a list")
	}
}

func overwrite(value reflect.Value) {
	switch value.Kind() {
	case reflect.Pointer, reflect.Interface:
		if !value.IsNil() {
			overwrite(value.Elem())
		}
	case reflect.Slice:
		for i := range value.Len() {
			overwrite(value.Index(i))
		}
	case reflect.Map:
		for _, key := range value.MapKeys() {
			overwrite(value.MapIndex(key))
			value.SetMapIndex(key, reflect.Zero(value.Type().Elem()))
		}
	case reflect.Struct:
		for i := range value.NumField() {
			overwrite(value.Field(i))
		}
	default:
	}
	if value.CanSet() {
		value.SetZero()
	}
}
