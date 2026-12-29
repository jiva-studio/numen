package transfer_test

import (
	"testing"

	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/transfer"
)

func TestASetNamesOnlyTheFilesItsMasksMatch(t *testing.T) {
	declared := transfer.MaskSet{".numen/demo/history/*.db", ".numen/demo/state.json"}
	for filePath, want := range map[string]bool{
		".numen/demo/history/atlas.db":  true,
		".numen/demo/state.json":        true,
		".numen/demo/history/.atlas.db": false,
		".numen/demo/history/Atlas.db":  false,
		".numen/demo/atlas.db":          false,
		".numen/demo/history/a/b.db":    false,
		".numen/demo/../state.json":     false,
		"demo/state.json":               false,
		".numen/settings.json":          false,
	} {
		if got := declared.IsDeclared(filePath); got != want {
			t.Errorf("IsDeclared(%q) = %v, want %v", filePath, got, want)
		}
	}
}
