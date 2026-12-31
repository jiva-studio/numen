package filelist

import (
	"context"
	"fmt"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/missingfiles"
)

func (u *ReportCompleteList) checkReceivedIndex(ctx context.Context, id domain.VaultID) error {
	link, err := u.deps.Links.ReadLink(ctx, id)
	if err != nil {
		return err
	}
	// A read from the zero cursor gives the head of the feed made with this index.
	page, err := u.deps.Host.GetFiles(id).ListFileChanges(ctx, host.FileChangeQuery{Events: []string{host.EventFileAdded}})
	if err != nil {
		return fmt.Errorf("read the file feed of the received share: %w", err)
	}
	last := link.FeedCursor.FeedID
	if last == page.Next.FeedID {
		return nil
	}
	if last != "" {
		if err := u.listReceivedFiles(ctx, id); err != nil {
			return err
		}
	}
	return u.deps.Links.UpdateLink(ctx, id, func(fresh *vaultlink.Link) error {
		fresh.FeedCursor = vaultlink.FeedCursor(page.Next)
		return nil
	})
}

func (u *ReportCompleteList) listReceivedFiles(ctx context.Context, id domain.VaultID) error {
	records, err := u.deps.Records.ReadRecords(ctx, id)
	if err != nil {
		return err
	}
	missing, err := missingfiles.FindRecords(ctx, u.deps.Host.GetFiles(id), transfer.GetNoteRecords(records), nil)
	if err != nil {
		return err
	}
	return missingfiles.List(ctx, u.deps.Host.GetAbsent(id), missing, nil)
}
