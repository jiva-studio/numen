package cloud_test

import (
	"errors"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/shared/syncprotocol"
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

func TestUploader_ACompletedUploadIsMissingAndCompletesAgain(t *testing.T) {
	c := stacktest.StartSession(t, stacktest.DefaultPlan)
	vault := c.CreateVault(t).ID
	uploads := cloud.NewUploader(c.Cloud.BlobAPI, c.Clock.Now)
	size := int64(syncprotocol.MaxBlobSize + 1)
	up, err := uploads.Start(t.Context(), vault, size)
	if err != nil {
		t.Fatal(err)
	}
	for number := 1; number <= up.PartCount; number++ {
		body := make([]byte, min(up.PartSize, size-int64(number-1)*up.PartSize))
		if err := uploads.PutPart(t.Context(), up, number, body); err != nil {
			t.Fatal(err)
		}
	}
	if err := uploads.Finish(t.Context(), up); err != nil {
		t.Fatal(err)
	}

	_, resumeErr := uploads.Resume(t.Context(), vault, up.Blob)
	finishErr := uploads.Finish(t.Context(), up)

	if !errors.Is(resumeErr, transfer.ErrUploadGone) {
		t.Errorf("Resume = %v, want ErrUploadGone for an upload the server completed", resumeErr)
	}
	if finishErr != nil {
		t.Errorf("the second Finish = %v, want nil", finishErr)
	}
	if got := len(c.ReadBlob(t, vault, up.Blob)); int64(got) != size {
		t.Errorf("the blob has %d bytes, want %d", got, size)
	}
}
