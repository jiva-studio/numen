package cloud_test

import (
	"errors"
	"testing"
	"time"

	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/internal/adapter/cloud"
)

func TestUploader_AbortOfAnUploadInAVaultTheServerDoesNotHoldReturnsUploadGone(t *testing.T) {
	c, _ := newWorld(t)
	uploads := cloud.NewUploader(c.Cloud.BlobAPI, c.Clock.Now)
	up := transfer.Upload{Vault: newVaultID(t), URL: "", ExpiresAt: time.Time{}, Blob: newVaultID(t), PartSize: 0, PartCount: 0, Done: nil}

	err := uploads.Abort(t.Context(), up)

	if !errors.Is(err, transfer.ErrUploadGone) {
		t.Errorf("error = %v, want ErrUploadGone", err)
	}
}
