package keptfiles

import (
	"context"
	"errors"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/window"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

// Set runs the keeping of the files of several kinds of data beside a window as one.
type Set struct {
	keepers []Keeper
	files   []*Files
	report  window.ErrorHandler
}

// NewSet returns the keeping over the use cases. A failure goes to report.
func NewSet(report window.ErrorHandler, keepers ...Keeper) *Set {
	set := &Set{keepers: keepers, report: report}
	for _, keeper := range keepers {
		set.files = append(set.files, NewFiles(keeper, report))
	}
	return set
}

// ReadArrived reads the files that came from other devices and are not read yet, before the keeping starts.
func (s *Set) ReadArrived(ctx context.Context) {
	for _, keeper := range s.keepers {
		if reader, isReader := keeper.(interface {
			ReadArrived(ctx context.Context, report window.ErrorHandler)
		}); isReader {
			reader.ReadArrived(ctx, s.report)
		}
	}
}

// Start starts every keeping.
func (s *Set) Start(ctx context.Context) {
	for _, one := range s.files {
		one.Start(ctx)
	}
}

// Wake tells every keeping that a file of the data of entryID came from another device.
func (s *Set) Wake(vaultID domain.VaultID, entryID string) {
	for _, keeper := range s.keepers {
		keeper.Wake(vaultID, entryID)
	}
}

// Leave writes what is in no file, when the application is left.
func (s *Set) Leave(ctx context.Context) error {
	var failures []error
	for _, one := range s.files {
		failures = append(failures, one.Leave(ctx))
	}
	return errors.Join(failures...)
}

// Stop ends every keeping.
func (s *Set) Stop(ctx context.Context) error {
	var failures []error
	for _, one := range s.files {
		failures = append(failures, one.Stop(ctx))
	}
	return errors.Join(failures...)
}
