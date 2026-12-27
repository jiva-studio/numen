package localchanges

import (
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/transfer"
)

func TestDetectMoves_FindsNoMoveWithoutOneMissingAndOneNewFileOfTheSameContent(t *testing.T) {
	tests := map[string]struct {
		missing map[string]string
		added   map[string]string
	}{
		"two new files have the hash of the missing file": {
			missing: map[string]string{"Papers/Report.pdf": "pdf bytes"},
			added:   map[string]string{"Papers/Copy 1.pdf": "pdf bytes", "Papers/Copy 2.pdf": "pdf bytes"},
		},
		"two missing files have the hash of the new file": {
			missing: map[string]string{"Papers/A.pdf": "pdf bytes", "Papers/B.pdf": "pdf bytes"},
			added:   map[string]string{"Papers/C.pdf": "pdf bytes"},
		},
		"the new file has the size and another hash": {
			missing: map[string]string{"Papers/Report.pdf": "aaaa"},
			added:   map[string]string{"Papers/Other.pdf": "bbbb"},
		},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			df := newDetectFixture()
			var records []transfer.FileRecord
			var id byte
			for path, content := range test.missing {
				id++
				records = append(records, makeDetectRecord(id, path, content))
			}
			for path, content := range test.added {
				df.state.sightings[path] = makeSettledSnapshot(df.clock.now, content)
			}

			found, err := df.uc.Execute(t.Context(), transfer.ScanInput{VaultID: "v1", Records: records}, df.state.sightings)

			if err != nil || len(found.Moves) != 0 {
				t.Errorf("Execute() = (%+v, %v), want no move", found.Moves, err)
			}
		})
	}
}

func TestDetectMoves_ListsAFileReplacedByAFolderOfItsNameAsRemovedOnceTheDelayPassed(t *testing.T) {
	df := newDetectFixture()
	df.files.statErr["Projects"] = host.ErrIsFolder
	df.state.absences["Projects"] = df.clock.now.Add(-df.delay).UnixNano()
	records := []transfer.FileRecord{makeDetectRecord(1, "Projects", "project list")}

	found, err := df.uc.Execute(t.Context(), transfer.ScanInput{VaultID: "v1", Records: records}, df.state.sightings)

	if err != nil || len(found.Removals) != 1 || found.Removals[0].Path != "Projects" {
		t.Errorf("Execute() = (%+v, %v), want the file Projects removed", found.Removals, err)
	}
}
