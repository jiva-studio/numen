package file_test

import (
	"math"
	"slices"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/usecase/file"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

// The 32-bit range is a limit of the wire to the window, which its converters enforce; the use case
// shows any passage of the file.
func TestFocusFileShowsASpanThatEndsPastThe32BitRange(t *testing.T) {
	focus, view, v := newFocusFile(t)

	passage := []domain.ByteRange{{Start: math.MaxInt32 - 2, End: math.MaxInt32 + 3}}

	err := focus.Execute(t.Context(), v, file.FocusFileInput{Path: talkPath, Ranges: passage})
	if err != nil {
		t.Fatal(err)
	}
	if len(view.requested) != 1 || !slices.Equal(view.requested[0].Ranges, passage) {
		t.Errorf("the window received %+v", view.requested)
	}
}
