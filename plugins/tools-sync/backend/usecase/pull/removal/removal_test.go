package removal

import (
	"errors"
	"testing"

	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/transfer"
)

func TestAdd_FailsWhenTheQueueIsAtTheLimit(t *testing.T) {
	q := &Queue{items: make([]removal, 100_000)}

	if err := q.add(removal{seq: 1}); !errors.Is(err, note.ErrTooManyPages) {
		t.Errorf("queue at the limit = %v, want ErrTooManyPages", err)
	}
}

func TestForget_DropsTheRemovalOfTheFileAndMovesTheFloorToTheNextOne(t *testing.T) {
	q := &Queue{items: []removal{
		{record: transfer.FileRecord{FileID: []byte{1}}, seq: 4},
		{record: transfer.FileRecord{FileID: []byte{2}}, seq: 9},
	}}

	q.Forget([]byte{1})

	if floor, isWaiting := q.GetFloor(); !isWaiting || floor != 8 {
		t.Errorf("floor = %d, %v, want 8 before the removal that still waits", floor, isWaiting)
	}
	q.Forget([]byte{2})
	if _, isWaiting := q.GetFloor(); isWaiting {
		t.Error("a removal still waits after both files came back")
	}
}
