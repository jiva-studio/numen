package changes

import (
	"errors"
	"testing"

	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/syncvault/syncvaulttest"
)

func TestExecute_ReturnsTheErrorOfTheLink(t *testing.T) {
	gone := errors.New("the link is gone")
	state := &syncvaulttest.State{Link: vaultlink.Link{UploadFailures: []vaultlink.UploadFailure{{Path: "Video.mp4"}}}, ReadLinkErr: gone}
	uc := NewReadChanges(Deps{State: state, Scan: &syncvaulttest.Scan{}, Detect: &syncvaulttest.Detect{}})

	found, err := uc.Execute(t.Context(), "Journal", false)

	if !errors.Is(err, gone) || len(found.Failures) != 0 {
		t.Errorf("Execute = (%+v, %v), want no failures and %v", found, err, gone)
	}
}
