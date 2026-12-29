package connection_test

import (
	"errors"
	"maps"
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/connection"
	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
)

func TestGetAddressAndSecretKeys(t *testing.T) {
	t.Parallel()
	fixed := "https://fixed.example"
	declaredFixed := manifest.ConnectionType{
		Fields: []manifest.ConnectionField{
			{Key: "other", Type: manifest.ConnectionFieldString},
			{Key: "url", Type: manifest.ConnectionFieldString, IsAddress: true, FixedValue: &fixed},
			{Key: "apiKey", Type: manifest.ConnectionFieldSecret},
			{Key: "orgSecret", Type: manifest.ConnectionFieldSecret},
		},
	}
	if got := connection.GetAddress(declaredFixed, map[string]any{"url": "https://ignored.example"}); got != fixed {
		t.Fatalf("fixed address = %q, want %q", got, fixed)
	}
	if got := connection.GetSecretKeys(declaredFixed); !slices.Equal(got, []string{"apiKey", "orgSecret"}) {
		t.Fatalf("secret keys = %v", got)
	}

	declaredDyn := manifest.ConnectionType{
		Fields: []manifest.ConnectionField{
			{Key: "url", Type: manifest.ConnectionFieldString, IsAddress: true},
		},
	}
	if got := connection.GetAddress(declaredDyn, map[string]any{"url": "https://dyn.example"}); got != "https://dyn.example" {
		t.Fatalf("dynamic address = %q", got)
	}
	if got := connection.GetAddress(declaredDyn, map[string]any{"url": 123}); got != "" {
		t.Fatalf("non-string address = %q, want empty", got)
	}
	if got := connection.GetAddress(manifest.ConnectionType{}, nil); got != "" {
		t.Fatalf("missing address field = %q, want empty", got)
	}
}

func TestNormalizeFieldsAndValues(t *testing.T) {
	t.Parallel()
	fixed := "locked"
	minVal := 1.0
	maxVal := 10.0
	stepVal := 0.5
	declared := manifest.ConnectionType{
		Fields: []manifest.ConnectionField{
			{Key: "text", Type: manifest.ConnectionFieldString},
			{Key: "file", Type: manifest.ConnectionFieldFile},
			{Key: "flag", Type: manifest.ConnectionFieldBoolean},
			{Key: "mode", Type: manifest.ConnectionFieldEnum, Options: manifest.SettingOptions{{Value: "fast"}, {Value: "accurate"}}},
			{Key: "temp", Type: manifest.ConnectionFieldNumber, Min: &minVal, Max: &maxVal, Step: &stepVal},
			{Key: "secret", Type: manifest.ConnectionFieldSecret},
			{Key: "fixed", Type: manifest.ConnectionFieldString, FixedValue: &fixed},
			{Key: "weird", Type: "custom"},
		},
	}

	for _, req := range []map[string]any{
		{"unknown": "x"},
		{"secret": "x"},
		{"fixed": "x"},
		{"weird": "x"},
		{"text": 42},
		{"flag": "true"},
		{"mode": 1},
		{"mode": "unknown"},
		{"temp": "not-a-number"},
		{"temp": math.NaN()},
		{"temp": math.Inf(1)},
		{"temp": 0.5},
		{"temp": 10.5},
		{"temp": 1.3},
	} {
		if _, err := connection.NormalizeFields(declared, req); !errors.Is(err, connection.ErrInvalidField) {
			t.Fatalf("NormalizeFields(%v) error = %v, want ErrInvalidField", req, err)
		}
	}

	out, err := connection.NormalizeFields(declared, map[string]any{
		"text": "",
		"file": "/tmp/a",
		"flag": false,
		"mode": "",
		"temp": int32(5),
	})
	if err != nil {
		t.Fatalf("NormalizeFields valid: %v", err)
	}
	if _, ok := out["text"]; ok {
		t.Fatalf("empty string should be omitted")
	}
	if _, ok := out["mode"]; ok {
		t.Fatalf("empty enum should be omitted")
	}
	if out["file"] != "/tmp/a" || out["flag"] != false || out["temp"] != float64(5) {
		t.Fatalf("out = %#v", out)
	}

	out, err = connection.NormalizeFields(declared, map[string]any{"text": nil, "mode": "fast"})
	if err != nil {
		t.Fatalf("NormalizeFields nil and enum: %v", err)
	}
	if _, ok := out["text"]; ok {
		t.Fatalf("nil value should be omitted")
	}
	if out["mode"] != "fast" {
		t.Fatalf("mode = %v, want fast", out["mode"])
	}

	for _, sample := range []any{float64(2), float32(2), int(2), int32(2), int64(2)} {
		if v, ok := connection.ReadFloat(sample); !ok || v != 2 {
			t.Fatalf("ReadFloat(%T) = (%v, %v)", sample, v, ok)
		}
	}
	if _, ok := connection.ReadFloat("2"); ok {
		t.Fatalf("ReadFloat(string) should be false")
	}
}

func TestARefusedValueNamesTheFieldAndWhatItAccepts(t *testing.T) {
	t.Parallel()
	minVal, maxVal, stepVal := 1.0, 2000000.0, 0.5
	declared := manifest.ConnectionType{Fields: []manifest.ConnectionField{
		{Key: "mode", Type: manifest.ConnectionFieldEnum, Options: manifest.SettingOptions{{Value: "fast"}}},
		{Key: "limit", Type: manifest.ConnectionFieldNumber, Min: &minVal, Max: &maxVal, Step: &stepVal},
	}}
	for _, c := range []struct {
		fields  map[string]any
		message string
		params  map[string]string
	}{
		{map[string]any{"mode": "slow"}, "connection.notAnOption", map[string]string{"field": "mode"}},
		{map[string]any{"limit": 0.5}, "connection.numberTooSmall", map[string]string{"field": "limit", "min": "1"}},
		{map[string]any{"limit": 2000001.0}, "connection.numberTooLarge", map[string]string{"field": "limit", "max": "2000000"}},
		{map[string]any{"limit": 1.3}, "connection.numberOffStep", map[string]string{"field": "limit", "step": "0.5", "start": "1"}},
	} {
		_, err := connection.NormalizeFields(declared, c.fields)
		invalid, isInvalid := errors.AsType[*connection.InvalidFieldError](err)
		if !isInvalid || invalid.Message != c.message || !maps.Equal(invalid.Params, c.params) {
			t.Errorf("NormalizeFields(%v) error = %#v, want %s with %v", c.fields, err, c.message, c.params)
		}
	}
}

func TestCheckSecretsNameAndRequired(t *testing.T) {
	t.Parallel()
	fixed := "fixed"
	declared := manifest.ConnectionType{
		Fields: []manifest.ConnectionField{
			{Key: "apiKey", Title: "connection.apiKey", Type: manifest.ConnectionFieldSecret, IsRequired: true},
			{Key: "host", Type: manifest.ConnectionFieldString, IsRequired: true},
			{Key: "fixedReq", Type: manifest.ConnectionFieldString, IsRequired: true, FixedValue: &fixed},
			{Key: "opt", Type: manifest.ConnectionFieldString},
		},
	}

	if err := connection.CheckSecretKeys(declared, map[string]string{"apiKey": "k"}); err != nil {
		t.Fatalf("valid secret key: %v", err)
	}
	if err := connection.CheckSecretKeys(declared, map[string]string{"other": "k"}); !errors.Is(err, connection.ErrInvalidField) {
		t.Fatalf("unknown secret key error = %v, want ErrInvalidField", err)
	}

	if got, err := connection.NormalizeName("  Main  "); err != nil || got != "Main" {
		t.Fatalf("NormalizeName = (%q, %v)", got, err)
	}
	if got, err := connection.NormalizeName("   "); err != nil || got != "" {
		t.Fatalf("blank NormalizeName = (%q, %v)", got, err)
	}
	if _, err := connection.NormalizeName(strings.Repeat("a", connection.MaxNameLength+1)); !errors.Is(err, connection.ErrInvalidField) {
		t.Fatalf("overlong name should fail with ErrInvalidField")
	}

	provided := connection.Type{Declaration: declared, EnglishTexts: manifest.EnglishTexts{"connection.apiKey": "API Key"}}
	if err := connection.CheckRequiredFields(provided, map[string]any{"host": "h"}, map[string]string{}); !errors.Is(err, connection.ErrInvalidField) || !strings.Contains(err.Error(), "API Key") {
		t.Fatalf("missing secret = %v, want title in message", err)
	}
	if err := connection.CheckRequiredFields(provided, map[string]any{}, map[string]string{"apiKey": "k"}); !errors.Is(err, connection.ErrInvalidField) || !strings.Contains(err.Error(), "host") {
		t.Fatalf("missing host = %v, want key in message", err)
	}
	if err := connection.CheckRequiredFields(provided, map[string]any{"host": "h"}, map[string]string{"apiKey": "k"}); err != nil {
		t.Fatalf("all required present = %v", err)
	}
}
