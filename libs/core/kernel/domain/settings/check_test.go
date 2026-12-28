package settings_test

import (
	"errors"
	"maps"
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/connection"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/settings"
	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
)

func TestCheckValuePathAndOwnerValidation(t *testing.T) {
	declared := func(owner string) ([]manifest.Setting, bool) {
		switch owner {
		case settings.AppOwner:
			return []manifest.Setting{
				{Key: "appearance.theme", Type: "string"},
			}, true
		case "plugin-a":
			return []manifest.Setting{
				{Key: "limit", Type: "number", Min: new(float64(1)), Max: new(float64(10))},
				{Key: "providers", Type: manifest.SettingTypeConnections, Discover: true},
				{Key: "fixed", Type: manifest.SettingTypeConnections, Discover: false},
			}, true
		default:
			return nil, false
		}
	}

	if err := settings.CheckValue(declared, nil, []string{"only-owner"}, "x"); !errors.Is(err, settings.ErrUndeclared) {
		t.Fatalf("short path gave %v, want ErrUndeclared", err)
	}

	err := settings.CheckValue(declared, nil, []string{"unknown-owner", "k"}, "x")
	if !errors.Is(err, settings.ErrUndeclared) || !strings.Contains(err.Error(), "no plugin declares settings") {
		t.Fatalf("unknown owner gave %v, want ErrUndeclared", err)
	}

	if err := settings.CheckValue(declared, nil, []string{settings.AppOwner, "appearance", ""}, "dark"); !errors.Is(err, settings.ErrUndeclared) {
		t.Fatalf("empty key segment gave %v, want ErrUndeclared", err)
	}

	if err := settings.CheckValue(declared, nil, []string{settings.AppOwner, "appearance", "theme"}, "dark"); err != nil {
		t.Fatalf("valid app nested key gave %v", err)
	}

	if err := settings.CheckValue(declared, nil, []string{"plugin-a", "nested", "key"}, "x"); !errors.Is(err, settings.ErrUndeclared) {
		t.Fatalf("plugin nested key gave %v, want ErrUndeclared", err)
	}

	if err := settings.CheckValue(declared, nil, []string{"plugin-a", "missing"}, "x"); !errors.Is(err, settings.ErrUndeclared) {
		t.Fatalf("undeclared key gave %v, want ErrUndeclared", err)
	}

	if err := settings.CheckValue(declared, nil, []string{"plugin-a", "limit"}, 5); err != nil {
		t.Fatalf("valid plugin setting gave %v", err)
	}
	if err := settings.CheckValue(declared, nil, []string{"plugin-a", "limit"}, 99); !errors.Is(err, settings.ErrOutOfRange) {
		t.Fatalf("out-of-range plugin setting gave %v, want ErrOutOfRange", err)
	}
}

func TestCheckValueHostFields(t *testing.T) {
	declared := func(owner string) ([]manifest.Setting, bool) {
		if owner != "plugin-a" {
			return nil, false
		}
		return []manifest.Setting{
			{Key: "providers", Type: manifest.SettingTypeConnections, Discover: true},
			{Key: "fixed", Type: manifest.SettingTypeConnections, Discover: false},
			{Key: "label", Type: manifest.SettingTypeString},
		}, true
	}

	// HostFieldEnabled
	for _, valid := range []any{true, false, nil} {
		if err := settings.CheckValue(declared, nil, []string{"plugin-a", settings.HostFieldEnabled}, valid); err != nil {
			t.Fatalf("enabled=%v gave %v", valid, err)
		}
	}
	if err := settings.CheckValue(declared, nil, []string{"plugin-a", settings.HostFieldEnabled}, "yes"); !errors.Is(err, settings.ErrWrongType) {
		t.Fatalf("non-bool enabled gave %v, want ErrWrongType", err)
	}

	// HostFieldKept
	for _, valid := range []any{true, false, nil} {
		if err := settings.CheckValue(declared, nil, []string{"plugin-a", settings.HostFieldKept}, valid); err != nil {
			t.Fatalf("kept=%v gave %v", valid, err)
		}
	}
	if err := settings.CheckValue(declared, nil, []string{"plugin-a", settings.HostFieldKept}, "yes"); !errors.Is(err, settings.ErrWrongType) {
		t.Fatalf("non-bool kept gave %v, want ErrWrongType", err)
	}

	// HostFieldDiscover
	if err := settings.CheckValue(declared, nil, []string{"plugin-a", settings.HostFieldDiscover}, nil); err != nil {
		t.Fatalf("discover=nil gave %v", err)
	}
	for _, choices := range []map[string]any{{}, {"providers": true}, {"providers": false}} {
		if err := settings.CheckValue(declared, nil, []string{"plugin-a", settings.HostFieldDiscover}, choices); err != nil {
			t.Fatalf("discover=%v gave %v", choices, err)
		}
	}
	if err := settings.CheckValue(declared, nil, []string{"plugin-a", settings.HostFieldDiscover}, "not-a-map"); !errors.Is(err, settings.ErrWrongType) {
		t.Fatalf("non-map discover gave %v, want ErrWrongType", err)
	}
	for _, key := range []string{"fixed", "label"} {
		if err := settings.CheckValue(declared, nil, []string{"plugin-a", settings.HostFieldDiscover}, map[string]any{key: true}); !errors.Is(err, settings.ErrUndeclared) {
			t.Fatalf("non-discoverable key %s gave %v, want ErrUndeclared", key, err)
		}
	}
	if err := settings.CheckValue(declared, nil, []string{"plugin-a", settings.HostFieldDiscover}, map[string]any{"providers": "yes"}); !errors.Is(err, settings.ErrWrongType) {
		t.Fatalf("non-bool discover value gave %v, want ErrWrongType", err)
	}
}

func TestCheckDeclaredScalarAndListTypes(t *testing.T) {
	if err := settings.CheckDeclared(manifest.Setting{Type: "boolean"}, nil, nil); err != nil {
		t.Fatalf("nil value gave %v", err)
	}

	// boolean
	if err := settings.CheckDeclared(manifest.Setting{Type: "boolean"}, nil, true); err != nil {
		t.Fatalf("bool gave %v", err)
	}
	for _, v := range []any{"true", 1.0} {
		if err := settings.CheckDeclared(manifest.Setting{Type: "boolean"}, nil, v); !errors.Is(err, settings.ErrWrongType) {
			t.Fatalf("non-bool %T(%v) gave %v, want ErrWrongType", v, v, err)
		}
	}

	// string and file
	for _, typ := range []string{"string", "file"} {
		if err := settings.CheckDeclared(manifest.Setting{Type: typ}, nil, "abc"); err != nil {
			t.Fatalf("%s valid gave %v", typ, err)
		}
		for _, v := range []any{123, true} {
			if err := settings.CheckDeclared(manifest.Setting{Type: typ}, nil, v); !errors.Is(err, settings.ErrWrongType) {
				t.Fatalf("%s non-string %T(%v) gave %v, want ErrWrongType", typ, v, v, err)
			}
		}
	}

	// number and range
	if err := settings.CheckDeclared(manifest.Setting{Type: "number"}, nil, 256.0); err != nil {
		t.Fatalf("unbounded number gave %v", err)
	}
	if err := settings.CheckDeclared(manifest.Setting{Type: "number"}, nil, "many"); !errors.Is(err, settings.ErrWrongType) {
		t.Fatalf("string for number gave %v, want ErrWrongType", err)
	}
	numSetting := manifest.Setting{Type: "range", Min: new(float64(0)), Max: new(float64(10))}
	for _, v := range []any{float64(0), float64(5), float32(2.5), int(3), float64(10), int64(10)} {
		if err := settings.CheckDeclared(numSetting, nil, v); err != nil {
			t.Fatalf("number %T(%v) gave %v", v, v, err)
		}
	}
	for _, v := range []any{"5", math.NaN(), math.Inf(1), math.Inf(-1)} {
		if err := settings.CheckDeclared(numSetting, nil, v); !errors.Is(err, settings.ErrWrongType) {
			t.Fatalf("invalid number %v gave %v, want ErrWrongType", v, err)
		}
	}
	for _, v := range []float64{-0.1, 10.1} {
		if err := settings.CheckDeclared(numSetting, nil, v); !errors.Is(err, settings.ErrOutOfRange) {
			t.Fatalf("range out-of-bounds %v gave %v, want ErrOutOfRange", v, err)
		}
	}
	if err := settings.CheckDeclared(manifest.Setting{Type: "number", Min: new(float64(5))}, nil, 4); !errors.Is(err, settings.ErrOutOfRange) || !strings.Contains(err.Error(), "+inf") {
		t.Fatalf("below min gave %v", err)
	}
	if err := settings.CheckDeclared(manifest.Setting{Type: "number", Max: new(float64(5))}, nil, 6); !errors.Is(err, settings.ErrOutOfRange) || !strings.Contains(err.Error(), "-inf") {
		t.Fatalf("above max gave %v", err)
	}

	// list
	listSetting := manifest.Setting{Type: manifest.SettingTypeList}
	if err := settings.CheckDeclared(listSetting, nil, []any{"a", "b"}); err != nil {
		t.Fatalf("valid list gave %v", err)
	}
	if err := settings.CheckDeclared(listSetting, nil, "a"); !errors.Is(err, settings.ErrWrongType) {
		t.Fatalf("non-slice list gave %v, want ErrWrongType", err)
	}
	if err := settings.CheckDeclared(listSetting, nil, []any{1}); !errors.Is(err, settings.ErrWrongType) {
		t.Fatalf("non-string list item gave %v, want ErrWrongType", err)
	}
	for _, blank := range []string{"", "   "} {
		if err := settings.CheckDeclared(listSetting, nil, []any{"a", blank}); !errors.Is(err, settings.ErrInvalidListItem) {
			t.Fatalf("blank list item %q gave %v, want ErrInvalidListItem", blank, err)
		}
	}
	if err := settings.CheckDeclared(listSetting, nil, []any{"a", "a"}); !errors.Is(err, settings.ErrInvalidListItem) {
		t.Fatalf("duplicate list item gave %v, want ErrInvalidListItem", err)
	}

	// unknown type is ignored
	if err := settings.CheckDeclared(manifest.Setting{Type: "custom"}, nil, 123); err != nil {
		t.Fatalf("unknown type gave %v", err)
	}
}

func TestCheckDeclaredEnum(t *testing.T) {
	staticEnum := manifest.Setting{
		Type: "enum",
		Options: manifest.SettingOptions{
			{Value: "light"},
			{Value: "dark"},
		},
	}
	if err := settings.CheckDeclared(staticEnum, nil, "dark"); err != nil {
		t.Fatalf("valid static enum gave %v", err)
	}
	if err := settings.CheckDeclared(staticEnum, nil, 42); !errors.Is(err, settings.ErrWrongType) {
		t.Fatalf("non-string enum gave %v, want ErrWrongType", err)
	}
	if err := settings.CheckDeclared(staticEnum, nil, "sepia"); !errors.Is(err, settings.ErrNotAnOption) {
		t.Fatalf("unknown static enum gave %v, want ErrNotAnOption", err)
	}

	regEnum := manifest.Setting{Type: "enum", OptionsFrom: settings.RegistryThemes}
	if err := settings.CheckDeclared(regEnum, nil, "any"); err != nil {
		t.Fatalf("nil registries gave %v", err)
	}
	registries := func(name string) ([]string, bool) {
		if name == settings.RegistryThemes {
			return []string{"nord", "solarized"}, true
		}
		return nil, false
	}
	if err := settings.CheckDeclared(regEnum, registries, "nord"); err != nil {
		t.Fatalf("valid registry enum gave %v", err)
	}
	if err := settings.CheckDeclared(regEnum, registries, "missing"); !errors.Is(err, settings.ErrNotAnOption) {
		t.Fatalf("unknown registry enum gave %v, want ErrNotAnOption", err)
	}

	byEnum := manifest.Setting{Type: "enum", OptionsBy: &manifest.OptionsBy{Setting: "other"}}
	if err := settings.CheckDeclared(byEnum, nil, "anything"); err != nil {
		t.Fatalf("optionsBy enum gave %v", err)
	}
}

func TestCheckDeclaredConnectionsAndFilterRows(t *testing.T) {
	typeID := manifest.GetConnectionTypeID("plugin-a", "ollama")
	pendingConn := connection.GetDetectedID(typeID, "llama3")

	registries := func(name string) ([]string, bool) {
		switch name {
		case settings.RegistryConnections:
			return []string{"c11111111"}, true
		case settings.RegistryDetectedConnections:
			return []string{"plugin-a/local/detected1"}, true
		case settings.RegistryPendingDetections:
			return []string{typeID}, true
		case settings.RegistryPluginsOfOtherTargets:
			return []string{"plugin-b"}, true
		default:
			return nil, false
		}
	}

	declared := manifest.Setting{
		Key:  "models",
		Type: manifest.SettingTypeConnections,
		Max:  new(float64(3)),
	}

	// Valid rows: stored, detected, pending detected, plus same connection with different options
	validRows := []any{
		map[string]any{settings.RowConnectionKey: "c11111111", "model": "a"},
		map[string]any{settings.RowConnectionKey: "plugin-a/local/detected1"},
		map[string]any{settings.RowConnectionKey: pendingConn, "model": "b"},
	}
	for name, rows := range map[string][]any{
		"no row":                       {},
		"stored, detected and pending": validRows,
		"a plugin of another application": {
			map[string]any{settings.RowConnectionKey: "plugin-b/cloud/model"},
		},
		"two models of one connection": {
			map[string]any{settings.RowConnectionKey: "c11111111", "model": "a"},
			map[string]any{settings.RowConnectionKey: "c11111111", "model": "b"},
		},
		"one model at two reasoning levels": {
			map[string]any{settings.RowConnectionKey: "c11111111", "model": "a"},
			map[string]any{settings.RowConnectionKey: "c11111111", "model": "a", "reasoning": "low"},
		},
	} {
		if err := settings.CheckDeclared(declared, registries, rows); err != nil {
			t.Errorf("%s gave %v", name, err)
		}
	}
	if err := settings.CheckDeclared(declared, registries, nil); err != nil {
		t.Errorf("a value that clears the rows gave %v", err)
	}

	// Non-list and too many rows
	if err := settings.CheckDeclared(declared, registries, "not-a-list"); !errors.Is(err, settings.ErrWrongType) {
		t.Fatalf("non-list gave %v, want ErrWrongType", err)
	}
	if err := settings.CheckDeclared(manifest.Setting{Type: manifest.SettingTypeConnections, Max: new(float64(1))}, registries, validRows); !errors.Is(err, settings.ErrOutOfRange) {
		t.Fatalf("too many rows gave %v, want ErrOutOfRange", err)
	}

	// Row-level validation errors
	badCases := map[string]struct {
		row  any
		want error
	}{
		"not object":           {row: "x", want: settings.ErrWrongType},
		"missing connection":   {row: map[string]any{"model": "a"}, want: settings.ErrWrongType},
		"non-string conn":      {row: map[string]any{settings.RowConnectionKey: 123}, want: settings.ErrWrongType},
		"empty connection":     {row: map[string]any{settings.RowConnectionKey: ""}, want: settings.ErrWrongType},
		"non-string option":    {row: map[string]any{settings.RowConnectionKey: "c11111111", "model": 1}, want: settings.ErrWrongType},
		"unknown connection":   {row: map[string]any{settings.RowConnectionKey: "c99999999"}, want: settings.ErrNotAnOption},
		"plugin not installed": {row: map[string]any{settings.RowConnectionKey: "plugin-c/cloud/model"}, want: settings.ErrNotAnOption},
	}
	for name, tc := range badCases {
		err := settings.CheckDeclared(declared, registries, []any{tc.row})
		if !errors.Is(err, tc.want) {
			t.Errorf("%s: got %v, want %v", name, err, tc.want)
		}
	}

	// Duplicate connection+options, whatever the order of the options
	options := map[string]any{settings.RowConnectionKey: "c11111111", "model": "a", "reasoning": "low", "effort": "1", "format": "json"}
	for range 20 {
		if err := settings.CheckDeclared(declared, registries, []any{options, maps.Clone(options)}); !errors.Is(err, settings.ErrWrongType) {
			t.Fatalf("duplicate row gave %v, want ErrWrongType", err)
		}
	}

	// Unchecked when registries is nil or lacks RegistryConnections
	unknownRow := []any{map[string]any{settings.RowConnectionKey: "c99999999"}}
	if err := settings.CheckDeclared(declared, nil, unknownRow); err != nil {
		t.Fatalf("nil registries gave %v", err)
	}
	emptyReg := func(string) ([]string, bool) { return nil, false }
	if err := settings.CheckDeclared(declared, emptyReg, unknownRow); err != nil {
		t.Fatalf("missing connections registry gave %v", err)
	}

	// FilterRows
	filterSetting := manifest.Setting{Type: manifest.SettingTypeConnections, Max: new(float64(2))}
	mixed := []any{
		map[string]any{settings.RowConnectionKey: "c11111111", "model": "a"},
		"bad-row",
		map[string]any{settings.RowConnectionKey: "c11111111", "model": "a"},
		map[string]any{settings.RowConnectionKey: "plugin-a/local/detected1"},
		map[string]any{settings.RowConnectionKey: pendingConn},
	}
	kept, issues := settings.FilterRows(filterSetting, registries, mixed)
	if len(kept) != 2 {
		t.Fatalf("FilterRows kept %d rows, want 2", len(kept))
	}
	if len(issues) != 3 {
		t.Fatalf("FilterRows reported %d issues, want 3: %+v", len(issues), issues)
	}
	if issues[0].Index != 2 || issues[1].Index != 3 || issues[2].Index != 5 {
		t.Fatalf("unexpected issue indices: %+v", issues)
	}
}

func TestPathHelpers(t *testing.T) {
	path := []string{"app", "appearance", "theme"}
	joined := settings.JoinPath(path)
	if got := settings.SplitPath(joined); !slices.Equal(got, path) {
		t.Fatalf("SplitPath(JoinPath(%v)) = %v", path, got)
	}
	if settings.IsPluginSetting([]string{settings.AppOwner, "theme"}) {
		t.Fatalf("app setting reported as plugin setting")
	}
	if settings.IsPluginSetting([]string{"plugin-a", "a", "b"}) {
		t.Fatalf("3-element path reported as plugin setting")
	}
	if !settings.IsPluginSetting([]string{"plugin-a", "limit"}) {
		t.Fatalf("plugin setting not reported as plugin setting")
	}
}

func TestCheckValueErrorsNameTheKeyAndTheFault(t *testing.T) {
	const pluginID = "md.numen.sample.speech"
	declared := func(owner string) ([]manifest.Setting, bool) {
		switch owner {
		case settings.AppOwner:
			return []manifest.Setting{{Key: "appearance.theme", Type: "enum", OptionsFrom: settings.RegistryThemes}}, true
		case pluginID:
			return []manifest.Setting{
				{Key: "model", Type: "enum", Options: manifest.SettingOptions{{Value: "small"}, {Value: "large"}}},
				{Key: "maxTokens", Type: "number"},
				{Key: "temperature", Type: "range", Min: new(float64(0)), Max: new(float64(2))},
				{Key: "label", Type: "string"},
				{Key: "verbose", Type: "boolean"},
				{Key: "port", Type: "number", Min: new(float64(1024))},
			}, true
		}
		return nil, false
	}
	installed := func(name string) ([]string, bool) { return []string{"preset:numen"}, name == settings.RegistryThemes }

	for _, one := range []struct {
		path   []string
		value  any
		want   string
		isKind error
	}{
		{[]string{"app"}, 1, `"app": no such setting`, settings.ErrUndeclared},
		{[]string{"md.numen.nobody", "model"}, "small", `"md.numen.nobody": no plugin declares settings under this name`, settings.ErrUndeclared},
		{[]string{pluginID, "mistyped"}, "small", `"md.numen.sample.speech.mistyped": no such setting`, settings.ErrUndeclared},
		{[]string{pluginID, "model", "size"}, "small", `"md.numen.sample.speech.model.size": no such setting: a plugin setting key is a single name`, settings.ErrUndeclared},
		{[]string{pluginID, "enabled"}, "yes", `"md.numen.sample.speech.enabled": wrong type: expected true or false`, settings.ErrWrongType},
		{[]string{pluginID, "verbose"}, 1.0, `"md.numen.sample.speech.verbose": wrong type: expected true or false`, settings.ErrWrongType},
		{[]string{pluginID, "label"}, 1.0, `"md.numen.sample.speech.label": wrong type: expected a string`, settings.ErrWrongType},
		{[]string{pluginID, "maxTokens"}, "many", `"md.numen.sample.speech.maxTokens": wrong type: expected a number`, settings.ErrWrongType},
		{[]string{pluginID, "model"}, 3.0, `"md.numen.sample.speech.model": wrong type: expected a string`, settings.ErrWrongType},
		{[]string{pluginID, "temperature"}, 5.0, `"md.numen.sample.speech.temperature": 5 is out of range 0..2`, settings.ErrOutOfRange},
		{[]string{pluginID, "port"}, 80.0, `"md.numen.sample.speech.port": 80 is out of range 1024..+inf`, settings.ErrOutOfRange},
		{[]string{pluginID, "model"}, "huge", `"md.numen.sample.speech.model": "huge" is not one of the options`, settings.ErrNotAnOption},
		{[]string{settings.AppOwner, "appearance", "theme"}, "mine:absent", `"app.appearance.theme": "mine:absent" is not one of the options listed in themes`, settings.ErrNotAnOption},
	} {
		err := settings.CheckValue(declared, installed, one.path, one.value)
		if err == nil || err.Error() != one.want || !errors.Is(err, one.isKind) {
			t.Errorf("%v = %v: said %v, want %q (%v)", one.path, one.value, err, one.want, one.isKind)
		}
	}
}
