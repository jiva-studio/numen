package keptfiles

import (
	"context"
	"errors"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/window"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

// ArrivedReader reads at once the files that came from other devices.
type ArrivedReader interface {
	ReadArrived(ctx context.Context, report window.ErrorHandler)
}

// Set runs the keeping of the files of several kinds of data beside a window as one.
type Set struct {
	keepers []Keeper
	files   []*Files
	report  window.ErrorHandler
	arrived []ArrivedReader
}

// NewSet returns the keeping over the use cases. A failure goes to report.
func NewSet(report window.ErrorHandler, keepers ...Keeper) *Set {
	set := &Set{keepers: keepers, report: report}
	for _, keeper := range keepers {
		set.files = append(set.files, NewFiles(keeper, report))
	}
	return set
}

// WithArrived returns the keeping that reads the files of reader when ReadArrived is called.
func (s *Set) WithArrived(reader ArrivedReader) *Set {
	s.arrived = append(s.arrived, reader)
	return s
}

// ReadArrived reads the files that came from other devices and are not read yet, before the keeping starts.
func (s *Set) ReadArrived(ctx context.Context) {
	for _, reader := range s.arrived {
		reader.ReadArrived(ctx, s.report)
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
