package upload

import (
	"bytes"
	"testing"

	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/transfer"
)

func TestFinishSent_FinishesTheSentUploadOfTheFileAfterAnotherFile(t *testing.T) {
	t.Parallel()
	p := newPartsRun(t)
	other := p.keep(t, 1)
	other.FileID = unitFileID(90)
	p.entries.entries = []transfer.UploadEntry{other, p.keep(t, 3)}
	p.uploads.resumeErr = transfer.ErrUploadGone

	result, isFinished := finishSent(t.Context(), p.run.deps, p.run.in)

	if !isFinished || !bytes.Equal(result.BlobID, []byte("blob-stored")) || result.BlobSize != 250 {
		t.Errorf("finishSent = %+v, %v, want the stored blob of 250 bytes finished", result, isFinished)
	}
}

func TestFinishSent_SkipsAnUploadThatIsNotWhollySent(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name   string
		change func(e *transfer.UploadEntry)
	}{
		{name: "an upload in one body", change: func(e *transfer.UploadEntry) { e.PartCount, e.PartsDone = 0, 0 }},
		{name: "an upload with a part not sent", change: func(e *transfer.UploadEntry) { e.PartsDone = 2 }},
		{name: "an upload of a file that changed", change: func(e *transfer.UploadEntry) { e.PlainHash = note.Hash([]byte("the file before")) }},
		{name: "an upload of format version 1", change: func(e *transfer.UploadEntry) { e.Version = 1 }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			p := newPartsRun(t)
			stored := p.keep(t, 3)
			tc.change(&stored)
			p.entries.entries = []transfer.UploadEntry{stored}
			p.uploads.resumeErr = transfer.ErrUploadGone

			_, isFinished := finishSent(t.Context(), p.run.deps, p.run.in)

			if isFinished || p.uploads.finishCalls != 0 {
				t.Errorf("finishSent = %v after %d completions, want the upload to go on", isFinished, p.uploads.finishCalls)
			}
		})
	}
}
