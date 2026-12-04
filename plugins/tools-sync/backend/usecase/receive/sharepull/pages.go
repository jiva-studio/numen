package sharepull

import (
	"context"
	"errors"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/receive/pullstate"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/receive/shareapply"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/receive/shareverify"
)

// pageRun reads the pages of the changes of one share and saves the records and the cursor after each page.
type pageRun struct {
	shares  ports.ShareReader
	format  note.ShareRevisionFormat
	records ports.Records
	links   ports.Links
	id      domain.VaultID
	shareID []byte
	link    *vaultlink.Link
	applier *shareapply.Applier
	state   *pullstate.State
}

func (u *PullShare) pull(ctx context.Context, id domain.VaultID, link *vaultlink.Link, share openedShare, state *pullstate.State) error {
	keys, authors, err := u.followLog(ctx, id, link, share)
	if err != nil {
		return err
	}
	verifier := shareverify.NewVerifier(u.deps.RevisionFormat, shareverify.Share{
		RootID: share.rootID, VaultID: link.Received.VaultID, Epoch: link.Received.Epoch, Authors: authors, Keys: keys,
	})
	applier := shareapply.NewApplier(
		shareapply.Deps{Files: u.deps.Host.GetFiles(id), Notes: u.deps.Notes, Blobs: u.deps.Shares, Opener: u.deps.Opener, Records: u.deps.Records},
		shareapply.Target{VaultID: id, ShareRootID: share.rootID, Received: link.Received}, verifier, state,
	)
	run := pageRun{
		shares: u.deps.Shares, format: u.deps.RevisionFormat, records: u.deps.Records, links: u.deps.Links, id: id, shareID: share.rootID, link: link,
		applier: applier, state: state,
	}
	return run.execute(ctx)
}

func (r pageRun) execute(ctx context.Context) error {
	since := r.link.ServerSeq
	for pages := 1; ; pages++ {
		page, err := r.shares.GetSharePage(ctx, r.shareID, since, 0)
		if err != nil {
			return err
		}
		isStopped, err := r.applyPage(ctx, page)
		if err != nil {
			return err
		}
		if err := r.save(ctx, page.NextSeq); err != nil {
			return err
		}
		if isStopped || !page.HasMore {
			return nil
		}
		if err := r.format.CheckPage(pages, since, page.NextSeq, page.HasMore); err != nil {
			return err
		}
		since = page.NextSeq
	}
}

func (r pageRun) applyPage(ctx context.Context, page note.SharePage) (bool, error) {
	for _, change := range page.Changes {
		err := r.applier.Apply(ctx, change)
		if errors.Is(err, shareapply.ErrRateLimited) {
			return true, nil
		}
		if err != nil {
			return false, err
		}
	}
	return false, nil
}

func (r pageRun) save(ctx context.Context, next uint64) error {
	if err := r.records.WriteRecords(ctx, r.id, r.state.ListRecords()); err != nil {
		return err
	}
	r.link.ServerSeq = r.state.GetCursor(next)
	return writeLink(ctx, r.links, r.id, *r.link)
}
