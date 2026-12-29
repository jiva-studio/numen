package changes

import (
	"errors"
	"testing"

	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/syncvault/syncvaulttest"
)

func TestExecute_ReturnsTheErrorOfTheLink(t *testing.T) {
	errLink := errors.New("the link is missing")
	state := &syncvaulttest.State{Link: vaultlink.Link{UploadFailures: []vaultlink.UploadFailure{{Path: "Video.mp4"}}}, ReadLinkErr: errLink}
	uc := NewReadChanges(Deps{State: state, Scan: &syncvaulttest.Scan{}, Detect: &syncvaulttest.Detect{}, Internal: &syncvaulttest.Internal{}})

	found, err := uc.Execute(t.Context(), "Journal", transfer.ScanMode{IsSettlingListed: false, IsUnreadableRefused: false})

	if !errors.Is(err, errLink) || len(found.Failures) != 0 {
		t.Errorf("Execute = (%+v, %v), want no failures and %v", found, err, errLink)
	}
}
