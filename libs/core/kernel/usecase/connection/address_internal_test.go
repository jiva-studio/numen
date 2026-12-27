package connection

import (
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
)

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
