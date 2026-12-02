package note

import "github.com/jiva-studio/numen/libs/shared/note/domain"

// WriteReporter is told that a write reached a file of the vault, whatever the index did after it.
type WriteReporter interface {
	ReportWrites(v domain.VaultID, outcomes ...error)
}

func reportWrites(r WriteReporter, v domain.VaultID, outcomes ...error) {
	if r != nil {
		r.ReportWrites(v, outcomes...)
	}
}
