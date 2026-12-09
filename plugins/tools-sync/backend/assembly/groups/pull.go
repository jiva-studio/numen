package groups

import (
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/download"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/pull"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/pull/adopt"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/pull/apply"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/pull/content"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/pull/fetch"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/pull/folder"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/pull/local"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/pull/page"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/pull/removal"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/pull/report"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/pull/rollback"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/pull/verify"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/pull/write"
)

// Pulls are what the pull of a vault reads, writes and reports with. Retries are kept while the plugin runs.
type Pulls struct {
	Revisions  ports.RevisionReader
	Format     note.RevisionFormat
	Crypto     ports.Crypto
	Host       ports.Host
	State      pull.State
	Unrestored ports.UnrestoredFiles
	Guard      removal.Guard
	Clock      ports.Clock
	Health     ports.Health
	LazyHeavy  bool
	Retries    *apply.Retries
	Blobs      ports.BlobReader
	Addresses  ports.BlobAddresses
	Progress   ports.TransferProgress
	Openers    ports.Openers
	Downloads  *download.DownloadFile
	Conflicts  write.Resolver
}

// NewPullChanges returns the pull of a vault, with the pieces of each run built over deps, that drops the kept uploads
// of new files through uploads. Without Retries the pull keeps its own.
func (deps Pulls) NewPullChanges(uploads pull.Uploader) *pull.PullChanges {
	if deps.Retries == nil {
		deps.Retries = apply.NewRetries()
	}
	return pull.NewPullChanges(pull.Deps{
		Crypto: deps.Crypto, State: deps.State, Unrestored: deps.Unrestored, Downloads: deps.Downloads, Uploads: uploads,
		Clock: deps.Clock, Runs: pullRuns{deps: deps},
	})
}

// pullRuns builds the pieces of each pull over the state it read.
type pullRuns struct {
	deps Pulls
}

// Build returns the pieces of one pull over the state it read.
func (b pullRuns) Build(state pull.RunState) pull.RunParts {
	deps, vault := b.deps, state.Input.VaultID
	verifier := verify.New(deps.Format, deps.Openers.Metas, state.Remote, state.Keys, state.Input)
	detector := rollback.New(state.Link, state.Unrestored)
	files := local.New(deps.Host, vault, deps.LazyHeavy)
	adopter := adopt.New(deps.Crypto, state.Remote, state.Records, files)
	fetcher := fetch.New(fetch.Deps{
		Blobs: deps.Blobs, Opener: deps.Openers.Blobs, Downloads: deps.Downloads, Files: files, Addresses: deps.Addresses, Progress: deps.Progress,
	}, vault, state.Remote)
	writer := write.New(
		write.Deps{Downloads: deps.Downloads, Conflicts: deps.Conflicts, Health: deps.Health, Clock: deps.Clock, Records: deps.State},
		write.Parts{
			Vault: vault, Fetcher: fetcher,
			Adopter: adopter, Files: files, Table: state.Records, Progress: state.Progress,
		},
	)
	removals := removal.New(deps.Guard, deps.Clock, vault, state.Link, files, state.Records)
	notes := report.New(deps.Health, vault)
	applier := apply.New(apply.Parts{
		Verifier: verifier, Detector: detector,
		Folders: folder.New(folder.Parts{
			Verifier: verifier, Detector: detector, Files: files, Table: state.Records, Progress: state.Progress,
		}),
		Content: content.New(content.Parts{
			Files: files, AbsentFiles: files, Adopter: adopter, Writer: writer, Table: state.Records, Progress: state.Progress,
		}),
		Fetches: fetcher, Removals: removals, Records: state.Records, Report: notes, Progress: state.Progress, Retries: deps.Retries, Clock: deps.Clock,
		Vault: vault,
	})
	pages := page.New(deps.Revisions, deps.Format, deps.State, page.Parts{
		Vault: vault, Remote: state.Remote, Link: state.Link, Progress: state.Progress,
	})
	return pull.RunParts{Pages: pages, Applier: applier, Removals: removals, Report: notes}
}
