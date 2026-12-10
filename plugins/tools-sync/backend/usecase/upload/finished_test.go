package upload_test

import (
	"testing"

	"github.com/jiva-studio/numen/libs/shared/syncprotocol/gen/numen/sync/v1/syncv1connect"
)

func TestUploadFile_SendsNoPartAgainAfterTheAnswerToTheCompletionIsLost(t *testing.T) {
	w := newWorld(t)
	source := w.newSource("Videos/Trip.bin", 1)
	fileID := newFileID(t)
	w.server.LoseNextResponse("/CompleteMultipartBlob")
	if _, err := w.use.Execute(t.Context(), w.input(source.GetPath(), source.GetStat(), fileID)); err == nil {
		t.Fatal("an upload whose completion answer was lost succeeded")
	}
	before := len(w.putParts(t))

	result, err := w.use.Execute(t.Context(), w.input(source.GetPath(), source.GetStat(), fileID))

	if err != nil {
		t.Fatal(err)
	}
	if got := len(w.putParts(t)) - before; got != 0 {
		t.Errorf("the second try sent %d parts, want none: the server holds the whole blob", got)
	}
	if got := w.countCalls(syncv1connect.BlobServiceReserveMultipartBlobProcedure); got != 1 {
		t.Errorf("multipart reservations = %d, want 1", got)
	}
	if body := w.readUploadedBody(t); len(body) == 0 || result.BlobSize == 0 {
		t.Errorf("blob of %d bytes stored, result size %d, want the blob", len(body), result.BlobSize)
	}
}
