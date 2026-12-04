package removal

import (
	"errors"
	"testing"

	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/note"
)

func TestAdd_FailsWhenTheQueueIsAtTheLimit(t *testing.T) {
	q := &Queue{items: make([]removal, 100_000)}

	if err := q.add(removal{}, 1); !errors.Is(err, note.ErrTooManyPages) {
		t.Errorf("queue at the limit = %v, want ErrTooManyPages", err)
	}
}
