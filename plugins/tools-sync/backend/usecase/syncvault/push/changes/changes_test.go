package changes

import (
	"testing"

	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/transfer"
)

func TestGetBasesMapsEachPathToItsBaseHash(t *testing.T) {
	bases := getBases([]transfer.FileRecord{
		{Path: "a.md", BaseHash: "ha"},
		{Path: "b.md", BaseHash: "hb"},
	})
	if bases["a.md"] != "ha" || bases["b.md"] != "hb" || len(bases) != 2 {
		t.Errorf("getBases = %+v", bases)
	}
}
