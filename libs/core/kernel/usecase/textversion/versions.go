package textversion

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"

	"github.com/jiva-studio/numen/libs/shared/note/domain"
	"github.com/jiva-studio/numen/libs/shared/note/edit"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/text"
	"github.com/jiva-studio/numen/libs/core/kernel/port/machineport"
)

// Versions records, replaces and removes the text versions of vault files, and keeps the files of
// their texts. Each change is reported to the Changes it was built with.
type Versions struct {
	texts   *Texts
	plugins TextPlugins
	clock   machineport.Clock
	changes versionReporter
	report  VaultReport
}

// VaultReport receives a vault whose files of texts changed on this device.
type VaultReport func(domain.VaultID)

// versionReporter receives the files whose versions changed.
type versionReporter interface {
	report(ctx context.Context, v domain.Vault, path string)
}

// NewVersions returns the versions use case over the texts, the enabled plugins that may record versions and the clock
// that dates new versions. changes receives every change, and report the vaults whose files of texts changed.
func NewVersions(texts *Texts, plugins TextPlugins, clock machineport.Clock, changes *Changes, report VaultReport) *Versions {
	return &Versions{texts: texts, plugins: plugins, clock: clock, changes: changes, report: report}
}

// PutVersion records a version of the plugin with its text, or replaces the one it has under the key. A replaced
// version keeps the time it was first made. A version made from the file itself is refused with ErrInvalidVersion
// where its InputHash is not the hash of the content the file has.
func (u *Versions) PutVersion(ctx context.Context, v domain.Vault, pluginID string, params plugin.TextPut) (domain.TextVersion, error) {
	if !u.plugins.IsEnabled(pluginID) {
		return domain.TextVersion{}, fmt.Errorf("%w: %s", text.ErrNotTextPlugin, pluginID)
	}
	return u.saveVersion(ctx, v, domain.TextVersion{
		Path: params.Path, PluginID: pluginID, Key: params.Key, Source: params.Source,
		SourceProperty: params.SourceProperty, Kind: params.Kind, InputHash: params.InputHash, IsPartial: params.IsPartial,
	}, params.KeptSegmentCount, params.Segments)
}

func (u *Versions) saveVersion(
	ctx context.Context, v domain.Vault, version domain.TextVersion, keptCount int, segments []domain.TextSegment,
) (domain.TextVersion, error) {
	if err := checkVersionFields(version); err != nil {
		return domain.TextVersion{}, err
	}
	contentHash, err := u.texts.findVersionedHash(ctx, v, version.Path)
	if err != nil && !errors.Is(err, text.ErrFileUnreadable) {
		return domain.TextVersion{}, err
	}
	records, err := u.texts.listRecords(ctx, v, version.Path, contentHash)
	if err != nil {
		return domain.TextVersion{}, err
	}
	chosen := text.ChooseRecords(records)
	root, err := u.getRoot(ctx, v, version, chosen)
	if err != nil {
		return domain.TextVersion{}, err
	}
	record := text.Record{Version: version, Root: root, WriteTime: u.clock.Now()}
	record.Version.CreateTime = record.WriteTime
	previous := indexOf(chosen, version.GetID())
	if previous >= 0 {
		record.Version.CreateTime = chosen[previous].Version.CreateTime
	}
	if keptCount != 0 {
		kept, err := u.readKeptSegments(ctx, v, records, chosen, record, keptCount)
		if err != nil {
			return domain.TextVersion{}, err
		}
		segments = slices.Concat(kept, segments)
	}
	return u.replaceVersion(ctx, v, record, segments, records)
}

func (u *Versions) replaceVersion(
	ctx context.Context, v domain.Vault, record text.Record, segments []domain.TextSegment, records []text.Record,
) (domain.TextVersion, error) {
	path, id := record.Version.Path, record.Version.GetID()
	files, err := u.texts.files.Open(v)
	if err != nil {
		return domain.TextVersion{}, err
	}
	name, err := files.WriteTextFile(ctx, record, segments)
	if err != nil {
		return domain.TextVersion{}, fmt.Errorf("write the text %s of %s: %w", id, path, err)
	}
	saved, err := u.texts.takeFile(ctx, v, name, path)
	if err != nil {
		return domain.TextVersion{}, fmt.Errorf("save version %s of %s: %w", id, path, err)
	}
	replaced := slices.DeleteFunc(slices.Clone(records), func(one text.Record) bool {
		isWholeKept := record.Version.IsPartial && !one.Version.IsPartial
		return one.Version.GetID() != id || one.Root != record.Root || one.Version.File == name || isWholeKept
	})
	outdated, err := u.listOutdated(ctx, v, record)
	if err != nil {
		return domain.TextVersion{}, err
	}
	if err := u.texts.deleteRecords(ctx, v, append(replaced, outdated...)); err != nil {
		return domain.TextVersion{}, err
	}
	u.changes.report(ctx, v, path)
	if !record.Version.IsPartial || len(outdated) > 0 {
		u.report(v.ID)
	}
	return saved.Version, nil
}

// listOutdated lists the versions the plugin made under the key from content the file had before, and no file has now.
func (u *Versions) listOutdated(ctx context.Context, v domain.Vault, record text.Record) ([]text.Record, error) {
	reader, err := u.texts.stores.OpenVersionReader(v)
	if err != nil {
		return nil, err
	}
	filed, err := reader.ListVersionsUnder(ctx, record.Version.Path)
	if err != nil {
		return nil, err
	}
	var outdated []text.Record
	for _, one := range filed {
		if one.Version.Path != record.Version.Path || one.Version.GetID() != record.Version.GetID() || one.Root == record.Root {
			continue
		}
		paths, err := reader.ListRootPaths(ctx, one.Root)
		if err != nil {
			return nil, err
		}
		if len(paths) == 0 {
			outdated = append(outdated, one)
		}
	}
	return outdated, nil
}

// readKeptSegments reads the segments a version keeps of the text it replaces: the partial text of this device, and
// where there is none the chosen one.
func (u *Versions) readKeptSegments(
	ctx context.Context, v domain.Vault, records, chosen []text.Record, record text.Record, count int,
) ([]domain.TextSegment, error) {
	partial := slices.DeleteFunc(slices.Clone(records), func(one text.Record) bool {
		return !one.Version.IsPartial || one.Root != record.Root
	})
	stored := text.ChooseRecords(partial)
	previous := indexOf(stored, record.Version.GetID())
	if previous < 0 {
		stored, previous = chosen, indexOf(chosen, record.Version.GetID())
	}
	if previous < 0 || count < 0 {
		return nil, fmt.Errorf("%w: it keeps %d segments of no version", text.ErrInvalidVersion, count)
	}
	files, err := u.texts.files.Open(v)
	if err != nil {
		return nil, err
	}
	version := stored[previous].Version
	file, err := files.ReadTextFile(ctx, version.File)
	if err != nil {
		return nil, fmt.Errorf("read text %s of %s: %w", version.GetID(), version.Path, err)
	}
	if count > len(file.Segments) {
		return nil, fmt.Errorf("%w: it keeps %d of the %d segments of %s", text.ErrInvalidVersion, count, len(file.Segments), version.GetID())
	}
	return file.Segments[:count], nil
}

func checkVersionFields(version domain.TextVersion) error {
	if version.Path == "" || version.Key == "" || version.Kind == "" {
		return fmt.Errorf("%w: path %q, key %q, kind %q", text.ErrInvalidVersion, version.Path, version.Key, version.Kind)
	}
	return nil
}

func (u *Versions) getRoot(ctx context.Context, v domain.Vault, version domain.TextVersion, chosen []text.Record) (text.Root, error) {
	if version.IsFromProperty() {
		if version.Source != "" || version.InputHash != "" {
			return text.Root{}, fmt.Errorf("%w: a version made from the property %s of %s has another source",
				text.ErrInvalidVersion, version.SourceProperty.Key, version.Path)
		}
		return text.Root{Property: version.SourceProperty}, nil
	}
	if version.Source != "" {
		i := indexOf(chosen, version.Source)
		if i < 0 || version.Source == version.GetID() {
			return text.Root{}, fmt.Errorf("%w: %s is no other version of %s", text.ErrInvalidVersion, version.Source, version.Path)
		}
		return chosen[i].Root, nil
	}
	return u.getContentRoot(ctx, v, version)
}

func (u *Versions) getContentRoot(ctx context.Context, v domain.Vault, version domain.TextVersion) (text.Root, error) {
	vault, err := u.texts.readers.Open(v)
	if err != nil {
		return text.Root{}, err
	}
	stat, err := vault.StatFile(ctx, version.Path)
	if err != nil && !errors.Is(err, edit.ErrNotANote) {
		return text.Root{}, fmt.Errorf("%w: %w", text.ErrInvalidVersion, markFileFailure(ctx, err))
	}
	hash, err := u.texts.GetContentHash(ctx, v, version.Path)
	if errors.Is(err, text.ErrFileUnreadable) {
		return text.Root{}, fmt.Errorf("%w: %w", text.ErrInvalidVersion, err)
	}
	if err != nil {
		return text.Root{}, err
	}
	if hash != version.InputHash {
		return text.Root{}, fmt.Errorf("%w: %s was made from other content than %s has", text.ErrInvalidVersion, version.GetID(), version.Path)
	}
	return text.Root{Size: stat.Size, Hash: hash}, nil
}

// DeleteVersion deletes the version of the file at the path, whichever plugin made it: its record and
// its text. The listener is notified that the file's versions changed. A version
// the file does not have is ErrInvalidVersion.
func (u *Versions) DeleteVersion(ctx context.Context, v domain.Vault, path string, id domain.TextVersionID) error {
	contentHash, err := u.texts.findVersionedHash(ctx, v, path)
	if err != nil {
		return err
	}
	records, err := u.texts.listRecords(ctx, v, path, contentHash)
	if err != nil {
		return err
	}
	records = slices.DeleteFunc(records, func(one text.Record) bool { return one.Version.GetID() != id })
	if len(records) == 0 {
		return fmt.Errorf("%w: %s has no version %s", text.ErrInvalidVersion, path, id)
	}
	if err := u.texts.deleteRecords(ctx, v, records); err != nil {
		return err
	}
	u.changes.report(ctx, v, path)
	u.report(v.ID)
	return nil
}

// DeletePluginVersions deletes every version a plugin made in a vault with its text,
// after the data of the plugin was deleted, and reports each file whose versions changed.
func (u *Versions) DeletePluginVersions(ctx context.Context, v domain.Vault, pluginID string) error {
	reader, records, err := u.texts.listVaultRecords(ctx, v)
	if err != nil {
		return err
	}
	records = slices.DeleteFunc(records, func(one text.Record) bool { return one.Version.PluginID != pluginID })
	if len(records) == 0 {
		return nil
	}
	paths, err := listRecordPaths(ctx, reader, records)
	if err != nil {
		return err
	}
	if err := u.texts.deleteRecords(ctx, v, records); err != nil {
		return fmt.Errorf("delete the versions of %s: %w", pluginID, err)
	}
	for _, path := range paths {
		u.changes.report(ctx, v, path)
	}
	u.report(v.ID)
	return nil
}

// editPrefix starts the key of a version created by editing another version.
const editPrefix = "edit-"

// CreateEdit records a user's edit as a new version derived from its source, made by the plugin the user edits
// in. The new version is the newest, and live while its chain is valid.
func (u *Versions) CreateEdit(ctx context.Context, v domain.Vault, edit text.Edit) (domain.TextVersion, error) {
	versions, _, err := u.texts.listFileVersions(ctx, v, edit.Path)
	if err != nil {
		return domain.TextVersion{}, err
	}
	i := slices.IndexFunc(versions, func(one domain.TextVersion) bool { return one.GetID() == edit.Source })
	if i < 0 {
		return domain.TextVersion{}, fmt.Errorf("%w: version %s of %s", text.ErrNoText, edit.Source, edit.Path)
	}
	source := versions[i]
	return u.saveVersion(ctx, v, domain.TextVersion{
		Path: edit.Path, PluginID: edit.PluginID, Key: editPrefix + strconv.FormatInt(u.clock.Now().UnixNano(), 36),
		Source: source.GetID(), Kind: source.Kind, InputHash: source.TextHash,
	}, 0, edit.Segments)
}

func indexOf(records []text.Record, id domain.TextVersionID) int {
	return slices.IndexFunc(records, func(one text.Record) bool { return one.Version.GetID() == id })
}
