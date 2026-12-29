package textversion

import (
	"context"

	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

// ListedFiles reports the files a vault lists and does not hold: the window shows them, and the texts the vault has
// of them are read.
type ListedFiles struct {
	changes *Changes
	show    func(domain.VaultID, []string)
}

// NewListedFiles returns the report over the changes of the texts and the window that shows the files.
func NewListedFiles(changes *Changes, show func(domain.VaultID, []string)) ListedFiles {
	return ListedFiles{changes: changes, show: show}
}

// Report shows the listed files and reports the ones whose live version changed.
func (u ListedFiles) Report(ctx context.Context, v domain.Vault, paths []string) {
	u.show(v.ID, paths)
	if err := u.changes.ReportFilesChanged(ctx, v, paths); err != nil {
		// The next pass over the vault reads the texts of the listed files too.
		return
	}
}
