package stacktest_test

import (
	"slices"
	"testing"

	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/stacktest"
)

func TestNewWordsFor_ReturnsTheSameWordsForTheSameLabel(t *testing.T) {
	same := slices.Equal(stacktest.NewWordsFor(t, "one"), stacktest.NewWordsFor(t, "one"))
	other := slices.Equal(stacktest.NewWordsFor(t, "one"), stacktest.NewWordsFor(t, "two"))

	if !same || other {
		t.Errorf("same label gives same words = %v, other label gives same words = %v; want true and false", same, other)
	}
}
