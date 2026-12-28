package cloud_test

import (
	"errors"
	"testing"
	"time"

	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/internal/adapter/cloud"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/stacktest"
)

func TestUploader_AbortInAVaultTheServerLacksReportsAMissingUpload(t *testing.T) {
	c := stacktest.StartSession(t, stacktest.DefaultPlan)
	uploads := cloud.NewUploader(c.Cloud.BlobAPI, c.Clock.Now)
	up := transfer.Upload{Vault: newVaultID(t), URL: "", ExpiresAt: time.Time{}, Blob: newVaultID(t), PartSize: 0, PartCount: 0, Done: nil}

	err := uploads.Abort(t.Context(), up)

	if !errors.Is(err, transfer.ErrUploadGone) {
		t.Errorf("error = %v, want ErrUploadGone", err)
	}
}
