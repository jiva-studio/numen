package textversion

import (
	"context"
	"errors"
	"maps"
	"slices"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
	"github.com/jiva-studio/numen/libs/shared/note/edit"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/text"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/vault"
	"github.com/jiva-studio/numen/libs/core/kernel/port/machineport"
	"github.com/jiva-studio/numen/libs/core/kernel/port/textport"
	"github.com/jiva-studio/numen/libs/core/kernel/port/vaultport"
)

// filesProvider is the capability of a plugin that lists files of a vault this device does not hold.
const filesProvider = "files.provider"

// MoveExclusion keeps the search for lost texts apart from the moves of the app, which file the versions
// of the moved paths at their new paths only after the files moved.
type MoveExclusion interface {
	// ExcludeMoves waits for the moves of the vault in progress and holds back new ones until released.
	ExcludeMoves(ctx context.Context, v domain.Vault) (release func(), err error)
}

// InstalledPlugins lists the plugins of the installation, disabled ones included. A list that is not known is empty.
type InstalledPlugins interface {
	ListPlugins() []manifest.DiscoveredPlugin
	IsPluginEnabled(id string) bool
}

// AbsentFiles lists the files a vault has and this device does not hold.
type AbsentFiles interface {
	ListAbsentFiles(ctx context.Context, v domain.Vault) ([]vault.AbsentFile, error)
}

// CompleteTimes is since when the files each plugin lists of a vault are complete, by the id of the plugin. A plugin that
// never listed files of the vault has no entry, and one whose list was never complete has the zero time.
type CompleteTimes interface {
	ListCompleteTimes(ctx context.Context, v domain.Vault) (map[string]time.Time, error)
}

// FileLists reads since when this device knows every file a vault has.
type FileLists struct {
	plugins InstalledPlugins
	absent  AbsentFiles
	times   CompleteTimes
}

func NewFileLists(plugins InstalledPlugins, absent AbsentFiles, times CompleteTimes) FileLists {
	return FileLists{plugins: plugins, absent: absent, times: times}
}

// FileListState is what is known of the files a vault has and this device does not hold. CompleteTime is the time all of
// them were listed at, and is zero where no plugin lists files of the vault.
type FileListState struct {
	IsComplete   bool
	CompleteTime time.Time
}

func (s FileListState) isCompleteSince(lost, now time.Time) bool {
	if !s.IsComplete || lost.IsZero() {
		return false
	}
	return s.CompleteTime.IsZero() || s.CompleteTime.After(lost) && !s.CompleteTime.After(now)
}

// ReadState returns the time of the oldest list of the installed plugins that list files of the vault. The lists are not
// complete while the plugins are not known, while one that listed files of the vault is disabled or has stated no time, and
// while a file is listed by a plugin that is not installed.
func (l FileLists) ReadState(ctx context.Context, v domain.Vault) (FileListState, error) {
	times, isComplete, err := l.readProviderTimes(ctx, v)
	if err != nil || !isComplete {
		return FileListState{}, err
	}
	absent, err := l.absent.ListAbsentFiles(ctx, v)
	if err != nil {
		return FileListState{}, err
	}
	isOfOther := func(one vault.AbsentFile) bool { return times[one.Provider].IsZero() }
	if slices.ContainsFunc(absent, isOfOther) {
		return FileListState{}, nil
	}
	state := FileListState{IsComplete: true}
	if len(times) > 0 {
		state.CompleteTime = slices.MinFunc(slices.Collect(maps.Values(times)), time.Time.Compare)
	}
	return state, nil
}

func (l FileLists) readProviderTimes(ctx context.Context, v domain.Vault) (map[string]time.Time, bool, error) {
	plugins := l.plugins.ListPlugins()
	if len(plugins) == 0 {
		return nil, false, nil
	}
	stated, err := l.times.ListCompleteTimes(ctx, v)
	if err != nil {
		return nil, false, err
	}
	times := map[string]time.Time{}
	for _, one := range plugins {
		id := one.Manifest.ID
		at, isListing := stated[id]
		if !isListing || !slices.Contains(one.Manifest.Capabilities, filesProvider) {
			continue
		}
		if at.IsZero() || !l.plugins.IsPluginEnabled(id) {
			return nil, false, nil
		}
		times[id] = at
	}
	return times, true, nil
}

// FileListReader reads since when the files of a vault are known.
type FileListReader interface {
	ReadState(ctx context.Context, v domain.Vault) (FileListState, error)
}

// LostTextDeps are what NewDeleteLostTexts builds the use case over. Report receives a vault that lost a text.
type LostTextDeps struct {
	Texts  *Texts
	Moves  MoveExclusion
	Files  FileListReader
	Clock  machineport.Clock
	Report VaultReport
}

// DeleteLostTexts deletes the texts of files that were deleted from a vault. A text whose root no file of the vault has is
// filed at no file with the time it was lost at, and is deleted once every file of the vault is known since a later time. A
// text that waits for a file this device never had is kept.
type DeleteLostTexts struct{ deps LostTextDeps }

func NewDeleteLostTexts(deps LostTextDeps) *DeleteLostTexts { return &DeleteLostTexts{deps: deps} }

// Execute looks for the lost texts of a vault once the index holds every file of it.
func (u *DeleteLostTexts) Execute(ctx context.Context, v domain.Vault) error {
	release, err := u.deps.Moves.ExcludeMoves(ctx, v)
	if err != nil {
		return err
	}
	defer release()
	// The state comes first: a file that is listed after the texts were looked for is not in it.
	state, err := u.deps.Files.ReadState(ctx, v)
	if err != nil {
		return err
	}
	lost, err := u.deps.Texts.records.stores.OpenLostVersions(v)
	if err != nil {
		return err
	}
	missing, err := lost.ListVersionsWithoutFile(ctx)
	if err != nil {
		return err
	}
	if err := u.setFoundPaths(ctx, v, missing); err != nil {
		return err
	}
	if missing, err = u.markTexts(ctx, v, lost, missing); err != nil {
		return err
	}
	return u.deleteTexts(ctx, v, u.chooseDeletable(missing, state))
}

// IsPassNeeded reports whether every file of the vault is known and Execute would mark or delete a text.
func (u *DeleteLostTexts) IsPassNeeded(ctx context.Context, v domain.Vault) (bool, error) {
	state, err := u.deps.Files.ReadState(ctx, v)
	if err != nil || !state.IsComplete {
		return false, err
	}
	lost, err := u.deps.Texts.records.stores.OpenLostVersions(v)
	if err != nil {
		return false, err
	}
	missing, err := lost.ListVersionsWithoutFile(ctx)
	if err != nil || len(missing) == 0 {
		return false, err
	}
	files, err := u.deps.Texts.records.readers.Open(v)
	if err != nil {
		return false, err
	}
	isUnmarked := func(one text.Record) bool { return isPathGone(ctx, files, one) }
	return slices.ContainsFunc(missing, isUnmarked) || len(u.chooseDeletable(missing, state)) > 0, nil
}

func isPathGone(ctx context.Context, files vaultport.VaultReader, one text.Record) bool {
	if one.Version.Path == "" {
		return false
	}
	// Any other error is a file that is there: one in the trash, one the vault ignores or one that cannot be read.
	_, err := files.StatFile(ctx, one.Version.Path)
	return err == nil || errors.Is(err, edit.ErrNotExist)
}

func (u *DeleteLostTexts) chooseDeletable(records []text.Record, state FileListState) []text.Record {
	now := u.deps.Clock.Now()
	return slices.DeleteFunc(slices.Clone(records), func(one text.Record) bool { return !state.isCompleteSince(one.LostTime, now) })
}

func (u *DeleteLostTexts) setFoundPaths(ctx context.Context, v domain.Vault, missing []text.Record) error {
	reader, err := u.deps.Texts.records.stores.OpenVersionReader(v)
	if err != nil {
		return err
	}
	records, err := reader.ListVersionsUnder(ctx, "")
	if err != nil {
		return err
	}
	isMissing := make(map[string]bool, len(missing))
	for _, one := range missing {
		isMissing[one.Version.File] = true
	}
	for _, one := range records {
		if one.LostTime.IsZero() || isMissing[one.Version.File] {
			continue
		}
		if err := u.setFoundPath(ctx, v, reader, one); err != nil {
			return err
		}
	}
	return nil
}

func (u *DeleteLostTexts) setFoundPath(ctx context.Context, v domain.Vault, reader textport.VersionReader, one text.Record) error {
	paths, err := reader.ListRootPaths(ctx, []text.Root{one.Root})
	if err != nil || len(paths) == 0 {
		return err
	}
	writer, err := u.deps.Texts.records.stores.OpenVersionWriter(v)
	if err != nil {
		return err
	}
	return writer.SetVersionPath(ctx, one.Version.File, paths[0])
}

func (u *DeleteLostTexts) markTexts(ctx context.Context, v domain.Vault, lost textport.LostVersions, missing []text.Record) ([]text.Record, error) {
	files, err := u.deps.Texts.records.readers.Open(v)
	if err != nil {
		return nil, err
	}
	marked := slices.Clone(missing)
	for i, one := range marked {
		if !isPathGone(ctx, files, one) {
			continue
		}
		lostTime := u.deps.Clock.Now()
		if err := lost.SetVersionLost(ctx, one.Version.File, lostTime); err != nil {
			return nil, err
		}
		marked[i].Version.Path, marked[i].LostTime = "", lostTime
	}
	return marked, nil
}

func (u *DeleteLostTexts) deleteTexts(ctx context.Context, v domain.Vault, records []text.Record) error {
	if len(records) == 0 {
		return nil
	}
	gone, err := vaultRoots{texts: u.deps.Texts}.excludeHeld(ctx, v, records)
	if err != nil || len(gone) == 0 {
		return err
	}
	err = u.deps.Texts.records.deleteRecords(ctx, v, gone)
	u.deps.Report(v.ID)
	return err
}
