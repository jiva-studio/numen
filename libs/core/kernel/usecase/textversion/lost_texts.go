package textversion

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
	"github.com/jiva-studio/numen/libs/shared/note/edit"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/text"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/vault"
	"github.com/jiva-studio/numen/libs/core/kernel/port/machineport"
	"github.com/jiva-studio/numen/libs/core/kernel/port/textport"
)

// lostPeriod is how long a text no file has is kept before it is deleted.
const lostPeriod = 24 * time.Hour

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
}

// AbsentFiles lists the files a vault has and this device does not hold.
type AbsentFiles interface {
	ListAbsentFiles(ctx context.Context, v domain.Vault) ([]vault.AbsentFile, error)
}

// FileLists tells whether the files a vault has are known on this device. While a plugin that lists absent files is
// installed, enabled or not, they are not: its list can be old, so a file it does not name can still be in the vault.
type FileLists struct {
	plugins InstalledPlugins
	absent  AbsentFiles
}

func NewFileLists(plugins InstalledPlugins, absent AbsentFiles) FileLists {
	return FileLists{plugins: plugins, absent: absent}
}

// IsComplete reports whether every file of the vault is held on this device.
func (l FileLists) IsComplete(ctx context.Context, v domain.Vault) (bool, error) {
	plugins := l.plugins.ListPlugins()
	hasProvider := slices.ContainsFunc(plugins, func(one manifest.DiscoveredPlugin) bool {
		return slices.Contains(one.Manifest.Capabilities, filesProvider)
	})
	if len(plugins) == 0 || hasProvider {
		return false, nil
	}
	absent, err := l.absent.ListAbsentFiles(ctx, v)
	return len(absent) == 0, err
}

// FileListCheck tells whether a file that is not in the index can still be in the vault.
type FileListCheck interface {
	IsComplete(ctx context.Context, v domain.Vault) (bool, error)
}

// LostTextDeps are what NewDeleteLostTexts builds the use case over. Report receives a vault that lost a text.
type LostTextDeps struct {
	Texts  *Texts
	Moves  MoveExclusion
	Files  FileListCheck
	Clock  machineport.Clock
	Report VaultReport
}

// DeleteLostTexts deletes the texts of files that were deleted from a vault. A text whose root no file of the vault has is
// filed at no file, and deleted a day later if no file has its root by then. A text that waits for a file this device never
// had is kept.
//
// No text is deleted while the files of the vault are not known.
type DeleteLostTexts struct{ deps LostTextDeps }

func NewDeleteLostTexts(deps LostTextDeps) *DeleteLostTexts { return &DeleteLostTexts{deps: deps} }

// Execute looks for the lost texts of a vault once the index holds every file of it.
func (u *DeleteLostTexts) Execute(ctx context.Context, v domain.Vault) error {
	release, err := u.deps.Moves.ExcludeMoves(ctx, v)
	if err != nil {
		return err
	}
	defer release()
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
	if err := u.markTexts(ctx, v, lost, missing); err != nil {
		return err
	}
	return u.deleteOldTexts(ctx, v, missing)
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

func (u *DeleteLostTexts) markTexts(ctx context.Context, v domain.Vault, lost textport.LostVersions, missing []text.Record) error {
	files, err := u.deps.Texts.records.readers.Open(v)
	if err != nil {
		return err
	}
	for _, one := range missing {
		if one.Version.Path == "" {
			continue
		}
		// A file in the trash or one the vault ignores is there and is not in the index.
		if _, err := files.StatFile(ctx, one.Version.Path); err != nil && !errors.Is(err, edit.ErrNotExist) {
			continue
		}
		if err := lost.SetVersionLost(ctx, one.Version.File, u.deps.Clock.Now()); err != nil {
			return err
		}
	}
	return nil
}

func (u *DeleteLostTexts) deleteOldTexts(ctx context.Context, v domain.Vault, missing []text.Record) error {
	now := u.deps.Clock.Now()
	old := slices.DeleteFunc(slices.Clone(missing), func(one text.Record) bool {
		return one.LostTime.IsZero() || now.Sub(one.LostTime) < lostPeriod
	})
	if len(old) == 0 {
		return nil
	}
	isComplete, err := u.deps.Files.IsComplete(ctx, v)
	if err != nil || !isComplete {
		return err
	}
	err = u.deps.Texts.records.deleteRecords(ctx, v, old)
	u.deps.Report(v.ID)
	return err
}
