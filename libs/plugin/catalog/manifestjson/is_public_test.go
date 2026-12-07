package manifestjson_test

import (
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/catalog/manifestjson"
)

func TestIsPublicDefaultsToTrueAndFollowsTheManifest(t *testing.T) {
	const head = `{"id": "org.example.a", "name": "A", "version": "1.0.0"`
	tests := []struct {
		name string
		json string
		want bool
	}{
		{"absent", head + `}`, true},
		{"true", head + `, "isPublic": true}`, true},
		{"false", head + `, "isPublic": false}`, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m, err := manifestjson.Decode([]byte(tt.json))

			if err != nil {
				t.Fatalf("Decode: %v", err)
			}
			if m.IsPublic != tt.want {
				t.Errorf("IsPublic = %v, want %v", m.IsPublic, tt.want)
			}
		})
	}
}

func TestIsPublicOfAnotherTypeIsRefused(t *testing.T) {
	_, err := manifestjson.Decode([]byte(`{"id": "org.example.a", "name": "A", "version": "1.0.0", "isPublic": "no"}`))

	if err == nil {
		t.Fatal("Decode accepted isPublic as a string")
	}
}
