// Package transfers is what moves the bodies of the files of a pass: the uploads and the downloads of the blobs and
// where their unfinished parts are kept. Downloads can share staging with fetch on demand.
package transfers

import (
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/download"
)

// Deps are the parts the transfers of a pass call. With LazyHeavy the pull leaves the files of the on-tap layer absent.
type Deps struct {
	BlobUploader    ports.BlobUploader
	BlobEncoder     ports.BlobEncoder
	Uploads         ports.Uploads
	UploadEntries   ports.UploadEntries
	DownloadBlobs   ports.BlobReader
	DownloadEntries ports.DownloadEntries
	Digests         ports.Digests
	LazyHeavy       bool
	Downloads       *download.DownloadFile
	Retries         *transfer.Retries
}
