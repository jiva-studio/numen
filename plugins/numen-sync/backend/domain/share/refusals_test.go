package share_test

import (
	"maps"
	"testing"

	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/share"
)

func TestGetRotationPendingText_NamesEveryFolderInQuotes(t *testing.T) {
	t.Parallel()
	text, params := share.GetRotationPendingText([]string{"Food", "Beds"})

	if want := map[string]string{"count": "2", "folders": `"Food", "Beds"`}; text != "health.shareKeyPending" || !maps.Equal(params, want) {
		t.Errorf("text = %q %v, want health.shareKeyPending %v", text, params, want)
	}
}
