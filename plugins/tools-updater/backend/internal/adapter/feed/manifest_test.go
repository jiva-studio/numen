package feed

import (
	"encoding/json"
	"errors"
	"testing"

	"github.com/jiva-studio/numen/plugins/tools-updater/backend/domain/release"
)

func TestAManifestAcceptsTheBuildAsNumberOrText(t *testing.T) {
	cases := map[string]release.Build{
		`{"version":"2026.10.1","build":950}`:                             950,
		`{"version":"2026.10.1","build":"950"}`:                           950,
		`{"version":"2026.10.1-nightly.7","build":"2026.10.1-nightly.7"}`: 7,
		`{"version":"2026.10.1","build":null}`:                            0,
		`{"version":"2026.10.1","build":true}`:                            0,
		`{"version":"2026.10.1","build":9.5}`:                             0,
		`{"version":"2026.10.1"}`:                                         0,
	}
	for body, want := range cases {
		manifest, err := readManifest([]byte(body))
		if err != nil {
			t.Fatalf("Read(%s): %v", body, err)
		}
		if manifest.Build != want {
			t.Errorf("Read(%s) build = %d, want %d", body, manifest.Build, want)
		}
	}

	build := buildRecord(42)
	if err := build.UnmarshalJSON([]byte("true")); err != nil || build != 0 {
		t.Errorf("UnmarshalJSON(true) = (%d, %v), want (0, nil)", build, err)
	}
	if err := build.UnmarshalJSON([]byte("{")); err == nil || errors.Unwrap(err) == nil {
		t.Errorf("UnmarshalJSON({) = %v, want wrapped decode error", err)
	}
}

func TestAManifestFailsOnTextThatIsNoJSON(t *testing.T) {
	_, err := readManifest([]byte("<html>"))
	if !errors.As(err, new(*json.SyntaxError)) {
		t.Errorf("Read error = %v, want SyntaxError", err)
	}
}
