package catalog

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
)

// Config is what an application hands the catalog. A nil Security leaves every entry without an
// audit, a provenance and a revocation.
type Config struct {
	Target     string
	Sources    []Source
	Security   SecurityFeed
	InstallDir string
	CacheDir   string
}

// EntryList is the merged entries of the sources, the revoked plugin versions the registry
// publishes, and the sources that could not be read in full.
type EntryList struct {
	Entries     []Entry
	Revocations []Revocation
	Errors      []*SourceError
}

// Service lists the plugins of every source and finds one among them.
type Service struct {
	sources  []Source
	security SecurityFeed
	env      manifest.Environment
}

var errNoTarget = errors.New("the catalog config names no target")

// NewService returns the service over the sources of the config.
func NewService(config Config) (*Service, error) {
	if strings.TrimSpace(config.Target) == "" {
		return nil, errNoTarget
	}
	return &Service{
		sources:  slices.Clone(config.Sources),
		security: config.Security,
		env:      manifest.Environment{Target: config.Target},
	}, nil
}

// List asks every source, merges the entries by plugin id, marks the entries the application
// cannot run and gives each entry what the registry publishes about its version. A source that
// fails does not remove the entries of the others: the error returned joins one *SourceError for
// each source that failed, the security feed among them, and the listing holds what the rest
// returned.
func (s *Service) List(ctx context.Context) (EntryList, error) {
	// gomutants:disable-next-line INTEGER_INCREMENT reason="lists starts with zero length and capacity len(s.sources)"
	lists := make([][]Entry, 0, len(s.sources))
	var failures []*SourceError
	for _, source := range s.sources {
		if err := ctx.Err(); err != nil {
			return EntryList{}, err
		}
		entries, err := source.List(ctx)
		if err != nil {
			failures = append(failures, &SourceError{Source: source.Name(), Err: err})
		}
		lists = append(lists, entries)
	}
	merged := mergeEntries(lists)
	state, failure := s.readSecurity(ctx)
	if failure != nil {
		failures = append(failures, failure)
	}
	for i := range merged {
		merged[i].Incompatibility = checkEntry(merged[i], s.env)
		merged[i] = state.ApplyTo(merged[i])
	}
	listing := EntryList{Entries: merged, Revocations: state.Revocations, Errors: failures}
	return listing, joinSourceErrors(failures)
}

func (s *Service) readSecurity(ctx context.Context) (SecurityState, *SourceError) {
	if s.security == nil {
		return SecurityState{Published: nil, Revocations: nil}, nil
	}
	state, err := s.security.ReadSecurity(ctx)
	if err != nil {
		return state, &SourceError{Source: s.security.Name(), Err: err}
	}
	return state, nil
}

func joinSourceErrors(failures []*SourceError) error {
	errs := make([]error, 0, len(failures))
	for _, failure := range failures {
		errs = append(errs, failure)
	}
	return errors.Join(errs...)
}

func checkEntry(entry Entry, env manifest.Environment) *manifest.IncompatibleError {
	if incompatible, ok := errors.AsType[*manifest.IncompatibleError](entry.Requirements.Check(env)); ok {
		return incompatible
	}
	return nil
}

// Get returns the entry of the plugin after the merge. The error is ErrNotFound when no source lists
// it, and the sources that failed are joined to it.
func (s *Service) Get(ctx context.Context, id string) (Entry, error) {
	listing, err := s.List(ctx)
	// gomutants:disable-next-line BRANCH_IF reason="List already returns empty entries when ctx is canceled"
	if ctxErr := ctx.Err(); ctxErr != nil {
		return Entry{}, ctxErr
	}
	for _, entry := range listing.Entries {
		if entry.ID == id {
			return entry, err
		}
	}
	return Entry{}, errors.Join(fmt.Errorf("plugin %q: %w", id, ErrNotFound), err)
}

// FindByTabKind returns the entry of the plugin that provides the kind of tab. A plugin the
// application cannot run or whose version is revoked does not provide it, and a plugin on disk is
// preferred to one on offer.
func (s *Service) FindByTabKind(ctx context.Context, kind string) (Entry, error) {
	listing, err := s.List(ctx)
	// gomutants:disable-next-line BRANCH_IF reason="List already returns empty entries when ctx is canceled"
	if ctxErr := ctx.Err(); ctxErr != nil {
		return Entry{}, ctxErr
	}
	var found *Entry
	for i := range listing.Entries {
		entry := &listing.Entries[i]
		if entry.Incompatibility != nil || entry.Revocation != nil || !entry.Contributes.TabKinds.Has(kind) {
			continue
		}
		if found == nil || (entry.State.IsOnDisk() && !found.State.IsOnDisk()) {
			found = entry
		}
	}
	if found == nil {
		return Entry{}, errors.Join(fmt.Errorf("tab kind %q: %w", kind, ErrNotFound), err)
	}
	return *found, err
}

// PrepareInstall returns the entry of an available plugin that the application can run. A plugin
// that is on disk is ErrAlreadyOnDisk, one the application cannot run is refused with the
// *manifest.IncompatibleError that says why, and a version the registry revokes with a
// *RevokedError.
func (s *Service) PrepareInstall(ctx context.Context, id string) (Entry, error) {
	entry, err := s.Get(ctx, id)
	if err != nil && entry.ID == "" {
		return Entry{}, err
	}
	switch {
	case entry.State.IsOnDisk():
		return Entry{}, fmt.Errorf("plugin %q: %w", id, ErrAlreadyOnDisk)
	case entry.Incompatibility != nil:
		return Entry{}, fmt.Errorf("plugin %q: %w", id, entry.Incompatibility)
	case entry.Revocation != nil:
		return Entry{}, &RevokedError{Revocation: *entry.Revocation, Version: entry.Version}
	}
	return entry, nil
}
