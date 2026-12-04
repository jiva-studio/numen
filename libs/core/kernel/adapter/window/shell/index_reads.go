package shell

import (
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/ensureindexed"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

// IndexReads tells the window each time a vault is read into the index.
type IndexReads struct {
	Report *ensureindexed.ReportRead
}

// ReportRead releases the failure shown for the vault and reports a change.
func (r *IndexReads) ReportRead(v domain.Vault) {
	r.Report.Execute(v)
}
