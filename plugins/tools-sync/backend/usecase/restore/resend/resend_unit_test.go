package resend

import (
	"context"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
)

type rejectingCommitter struct{}

func (rejectingCommitter) Execute(_ context.Context, in ports.CommitInput) ([]ports.CommitOutcome, error) {
	if len(in.Files[0].FileID) > 0 {
		return nil, transfer.ErrInvalidRevision
	}
	return []ports.CommitOutcome{{Path: in.Files[0].Path, Status: transfer.StorageRejected}}, nil
}

type writtenRecords struct{ list []transfer.FileRecord }

func (w *writtenRecords) ReadRecords(context.Context, domain.VaultID) ([]transfer.FileRecord, error) {
	return w.list, nil
}

func (w *writtenRecords) WriteRecords(_ context.Context, _ domain.VaultID, list []transfer.FileRecord) error {
	w.list = list
	return nil
}

func TestSend_DropsTheRecordOfARecreatedFileTheStorageRejectedAsNew(t *testing.T) {
	fileID := []byte("plan-file-id-001")
	record := transfer.NewEmptyRecord()
	record.FileID, record.Path, record.BaseHash, record.HeadRev, record.Version = fileID, "Plan.md", "h-tea", []byte("lost-head"), 2
	records := &writtenRecords{list: nil}
	target := ports.RecoveryTarget{VaultID: "v1", Records: transfer.NewTable([]transfer.FileRecord{record})}
	sender := NewSender(Deps{Commit: rejectingCommitter{}, Remove: nil, Records: records, Clock: nil})
	file := transfer.File{FileID: fileID, Path: "Plan.md", Content: []byte("tea")}

	if err := sender.Send(t.Context(), target, []transfer.File{file}); err != nil {
		t.Fatal(err)
	}

	if _, ok := target.Records.Get(fileID); ok {
		t.Errorf("records = %+v, want the record dropped so the push sends the file as new", target.Records.List())
	}
}
