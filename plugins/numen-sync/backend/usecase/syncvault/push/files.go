package push

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
)

const (
	maxBatchFiles = 200
	maxBatchBytes = 16 << 20
)

// files commits the changed files of a vault in batches and keeps the records after each batch.
type files struct {
	commit  Committer
	host    ports.Host
	records ports.Records
	clock   ports.Clock
	sent    ports.TransferProgress
}

func (f *files) send(ctx context.Context, p *pass, vault transfer.Vault, records []transfer.FileRecord, changes []transfer.Change) ([]transfer.FileRecord, bool, error) {
	f.addPendingBytes(p, changes)
	isRetry := false
	for len(changes) > 0 {
		batch, rest := takeBatch(changes)
		changes = rest
		sent, isAgain, err := f.sendBatch(ctx, p, vault, records, batch)
		if err != nil {
			return sent, false, err
		}
		records, isRetry = sent, isRetry || isAgain
		if err := f.records.WriteRecords(ctx, p.id, records); err != nil {
			return records, false, err
		}
	}
	return records, isRetry, errors.Join(p.failed...)
}

func takeBatch(changes []transfer.Change) (batch, rest []transfer.Change) {
	total := int64(0)
	for i, change := range changes {
		if change.Size <= note.SmallFileLimit {
			total += change.Size
		}
		if i >= maxBatchFiles || (i > 0 && total > maxBatchBytes) {
			return changes[:i], changes[i:]
		}
	}
	return changes, nil
}

func (f *files) sendBatch(ctx context.Context, p *pass, vault transfer.Vault, records []transfer.FileRecord, changes []transfer.Change) ([]transfer.FileRecord, bool, error) {
	read, err := f.readFiles(ctx, p, records, changes)
	if err != nil || len(read) == 0 {
		return records, false, err
	}
	if records, err = f.markSent(ctx, p.id, records, changes, read); err != nil {
		return records, false, err
	}
	input := ports.CommitInput{VaultID: p.id, Vault: vault, Files: read, Shares: p.shares}
	outcomes, err := f.commit.Execute(ctx, input)
	if err != nil {
		return p.apply(records, outcomes), false, err
	}
	if again := getEditsOverRemovals(read, outcomes); len(again) > 0 {
		input.Files = make([]transfer.File, len(again))
		for i, one := range again {
			input.Files[i] = one.file
		}
		second, err := f.commit.Execute(ctx, input)
		if err != nil {
			return p.apply(records, outcomes), false, err
		}
		for i, one := range again {
			outcomes[one.index] = second[i]
			if second[i].Status == transfer.Committed && len(one.replaced) > 0 {
				records = slices.DeleteFunc(records, func(record transfer.FileRecord) bool { return bytes.Equal(record.FileID, one.replaced) })
			}
		}
	}
	p.recordClashes(outcomes)
	p.recordFailures(changes, outcomes, f.clock)
	p.markStaleEpoch(outcomes)
	return p.apply(records, outcomes), hasMismatch(outcomes), nil
}

// repeat is a file whose revision the server refused because the head of the file is a removal, or is gone, with the
// parent the file is committed under the second time. A file whose head is gone is committed as a new file and
// replaced names the id it had: the server keeps the version of a pruned file, which no call reads, so only a new id
// is sure to be accepted.
type repeat struct {
	index    int
	file     transfer.File
	replaced []byte
}

func getEditsOverRemovals(read []transfer.File, outcomes []ports.CommitOutcome) []repeat {
	var again []repeat
	for i, outcome := range outcomes {
		// A removal wins over a change of a file of the service folder, so it is not sent again over the removal.
		if outcome.Status != transfer.ParentMismatch || transfer.IsInternal(read[i].Path) {
			continue
		}
		file := read[i]
		var replaced []byte
		switch {
		case outcome.Head == nil && len(file.ParentRev) > 0:
			replaced = file.FileID
			file.FileID, file.ParentRev, file.ParentVersion = nil, nil, 0
		case isRemoved(outcome):
			file.ParentRev, file.ParentVersion = outcome.Head.ID, outcome.Head.Revision.FileVersion
		default:
			continue
		}
		again = append(again, repeat{index: i, file: file, replaced: replaced})
	}
	return again
}

func (f *files) readFiles(ctx context.Context, p *pass, records []transfer.FileRecord, changes []transfer.Change) ([]transfer.File, error) {
	var read []transfer.File
	for _, change := range changes {
		if slices.Contains(p.conflicts, change.Path) {
			continue
		}
		file := transfer.File{FileID: nil, ParentRev: nil, ParentVersion: 0, Path: change.Path, Content: nil, ModifiedAt: change.ModifiedAt, Stat: nil}
		isFound, err := readBody(ctx, f.host, p.id, &file, change.Size)
		if err != nil && ctx.Err() != nil {
			return nil, err
		}
		if err != nil {
			p.failed = append(p.failed, fmt.Errorf("read %s: %w", change.Path, err))
			continue
		}
		if !isFound {
			continue
		}
		if at := slices.IndexFunc(records, func(one transfer.FileRecord) bool { return one.Path == change.Path }); at >= 0 {
			file.FileID, file.ParentRev, file.ParentVersion = records[at].FileID, records[at].HeadRev, records[at].Version
		}
		read = append(read, file)
	}
	return read, nil
}

func readBody(ctx context.Context, vaults ports.Host, id domain.VaultID, file *transfer.File, size int64) (bool, error) {
	if size > note.SmallFileLimit {
		stat, err := vaults.GetFiles(id).StatFile(ctx, file.Path)
		if err != nil {
			return false, ignoreMissing(err)
		}
		file.Stat = &stat
		if transfer.IsInternal(file.Path) {
			file.ModifiedAt = stat.ModTime.UnixNano()
		}
		return true, nil
	}
	part, err := vaults.GetTransfers(id).ReadBytes(ctx, file.Path, 0, note.SmallFileLimit)
	if err != nil {
		return false, ignoreMissing(err)
	}
	if part.Stat.Size > note.SmallFileLimit {
		file.Stat = &part.Stat
		return true, nil
	}
	if int64(len(part.Content)) != part.Stat.Size {
		return false, nil
	}
	file.Content = part.Content
	if transfer.IsInternal(file.Path) {
		return takeContentTime(ctx, vaults, id, file, part.Stat.ModTime)
	}
	return true, nil
}

func takeContentTime(ctx context.Context, vaults ports.Host, id domain.VaultID, file *transfer.File, readAt time.Time) (bool, error) {
	stat, err := vaults.GetFiles(id).StatFile(ctx, file.Path)
	if err != nil {
		return false, ignoreMissing(err)
	}
	if stat.Hash != note.Hash(file.Content) || !stat.ModTime.Equal(readAt) {
		return false, nil
	}
	file.ModifiedAt = readAt.UnixNano()
	return true, nil
}

func ignoreMissing(err error) error {
	if errors.Is(err, host.ErrNotExist) {
		return nil
	}
	return err
}

func (f *files) markSent(ctx context.Context, id domain.VaultID, records []transfer.FileRecord, changes []transfer.Change, read []transfer.File) ([]transfer.FileRecord, error) {
	records = slices.Clone(records)
	isMarked := false
	for _, file := range read {
		at := slices.IndexFunc(records, func(one transfer.FileRecord) bool {
			return len(file.FileID) > 0 && bytes.Equal(one.FileID, file.FileID)
		})
		change := slices.IndexFunc(changes, func(one transfer.Change) bool { return one.Path == file.Path })
		if at < 0 || change < 0 || records[at].SentHash != "" {
			continue
		}
		records[at].SentHash, isMarked = changes[change].Hash, true
	}
	if !isMarked {
		return records, nil
	}
	return records, f.records.WriteRecords(ctx, id, records)
}

func (f *files) addPendingBytes(p *pass, changes []transfer.Change) {
	if f.sent == nil {
		return
	}
	for _, change := range changes {
		if p.counted[change.Path] || slices.Contains(p.conflicts, change.Path) {
			continue
		}
		p.counted[change.Path] = true
		f.sent.AddPendingBytes(p.id, change.Size)
	}
}
