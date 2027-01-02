package connection

import (
	"errors"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/connection"
	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
)

func TestCheckAddressValidatesOnlyTheEditableAddress(t *testing.T) {
	fixed := "https://example.org"
	declared := manifest.ConnectionType{Fields: []manifest.ConnectionField{
		{Key: "label"},
		{Key: "fixed", IsAddress: true, FixedValue: &fixed},
		{Key: "url", IsAddress: true},
	}}
	values := map[string]any{"label": "name", "fixed": "invalid", "url": "http://example.org"}
	if err := checkAddress(declared, values, false); err != nil {
		t.Fatal(err)
	}
	var invalid *connection.InvalidFieldError
	if err := checkAddress(declared, values, true); !errors.As(err, &invalid) || invalid.Message != messageAddressInsecure {
		t.Errorf("checkAddress with key = %v, want insecure address", err)
	}
	values["url"] = "ftp://example.org"
	if err := checkAddress(declared, values, false); !errors.As(err, &invalid) || invalid.Message != messageAddressScheme {
		t.Errorf("checkAddress without key = %v, want invalid scheme", err)
	}
}

func TestCheckAddressIgnoresAConnectionWithoutAnAddress(t *testing.T) {
	withAddress := []manifest.ConnectionField{{Key: "url", Type: manifest.ConnectionFieldString, IsAddress: true}}
	for name, c := range map[string]struct {
		fields []manifest.ConnectionField
		values map[string]any
	}{
		"no address field": {
			fields: []manifest.ConnectionField{
				{Key: "apiKey", Title: "API Key", Type: secretFieldType, IsRequired: true},
				{Key: "host", Type: manifest.ConnectionFieldString, IsRequired: true},
			},
			values: map[string]any{},
		},
		"an empty address":           {withAddress, map[string]any{"url": ""}},
		"an address that is no text": {withAddress, map[string]any{"url": 123}},
	} {
		t.Run(name, func(t *testing.T) {
			if err := checkAddress(manifest.ConnectionType{Fields: c.fields}, c.values, false); err != nil {
				t.Errorf("checkAddress = %v", err)
			}
		})
	}
}
