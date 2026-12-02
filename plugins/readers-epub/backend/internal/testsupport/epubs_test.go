package testsupport_test

import (
	"archive/zip"
	"bytes"
	"testing"

	"github.com/jiva-studio/numen/plugins/readers-epub/backend/internal/testsupport"
)

func TestHelpersBuildValidArchives(t *testing.T) {
	if len(testsupport.GetPNGBytes()) == 0 {
		t.Fatal("GetPNGBytes returned empty slice")
	}

	archives := map[string][]byte{
		"image":     testsupport.CreateImageEpub(t),
		"encrypted": testsupport.CreateEncryptedEpub(t),
		"guided":    testsupport.CreateGuidedEpub(t),
		"nocont":    testsupport.CreateZipWithoutContainer(t),
	}
	for name, raw := range archives {
		zr, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
		if err != nil {
			t.Fatalf("%s: invalid zip: %v", name, err)
		}
		if len(zr.File) == 0 {
			t.Fatalf("%s: empty archive", name)
		}
	}
}
