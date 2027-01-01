package textversion

import (
	"context"
	"fmt"
	"slices"
	"strconv"

	"github.com/jiva-studio/numen/libs/shared/note/domain"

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
}

// VaultReport receives a vault whose files of texts changed on this device.
type VaultReport func(domain.VaultID)

// versionReporter receives the files whose versions changed.
type versionReporter interface {
	report(ctx context.Context, v domain.Vault, path string)
	ReportTextFiles(vaultID domain.VaultID)
}

// NewVersions returns the versions use case over the texts, the enabled plugins that may record versions and the clock
// that dates new versions. changes receives every change.
func NewVersions(texts *Texts, plugins TextPlugins, clock machineport.Clock, changes *Changes) *Versions {
	return &Versions{texts: texts, plugins: plugins, clock: clock, changes: changes}
}

// newVersion is a version to save: its text is the first keptCount segments of the version stored under its key, and
// segments after them. inputSize is the size of the content the version is made from, zero where it is not known.
type newVersion struct {
	version   domain.TextVersion
	inputSize int64
	keptCount int
	segments  []domain.TextSegment
}

// PutVersion records a version of the plugin with its text, or replaces the one it has under the key. A replaced
// version keeps the time it was first made. A version made from a file belongs to the content of InputHash: where the
// file at the path has other content or is gone, the version is filed at the file that has the content, or at none until
// one turns up. It is refused with ErrInvalidVersion where InputSize does not tell the size of that content.
func (u *Versions) PutVersion(ctx context.Context, v domain.Vault, pluginID string, params plugin.TextPut) (domain.TextVersion, error) {
	if !u.plugins.IsEnabled(pluginID) {
		return domain.TextVersion{}, fmt.Errorf("%w: %s", text.ErrNotTextPlugin, pluginID)
	}
	for i, segment := range params.Segments {
		if !segment.LineConfidence.IsValidFor(segment.Text) {
			return domain.TextVersion{}, fmt.Errorf("%w: invalid line confidence in segment %d", text.ErrInvalidVersion, i)
		}
	}
	return u.saveVersion(ctx, v, newVersion{
		version: domain.TextVersion{
			Path: params.Path, PluginID: pluginID, Key: params.Key, Source: params.Source,
			SourceProperty: params.SourceProperty, Kind: params.Kind, InputHash: params.InputHash, IsPartial: params.IsPartial,
		},
		inputSize: params.InputSize, keptCount: params.KeptSegmentCount, segments: params.Segments,
	})
}

func (u *Versions) saveVersion(ctx context.Context, v domain.Vault, one newVersion) (domain.TextVersion, error) {
	if err := checkVersionFields(one.version); err != nil {
		return domain.TextVersion{}, err
	}
	from, err := originFinder{texts: u.texts}.findOrigin(ctx, v, one.version, one.inputSize)
	if err != nil {
		return domain.TextVersion{}, err
	}
	record := text.Record{Version: one.version, Root: from.root, WriteTime: u.clock.Now()}
	record.Version.Path, record.Version.CreateTime = from.path, record.WriteTime
	chosen := text.ChooseRecords(from.records)
	if previous := indexOf(chosen, record.Version.GetID()); previous >= 0 {
		record.Version.CreateTime = chosen[previous].Version.CreateTime
	}
	segments := one.segments
	if one.keptCount != 0 {
		kept, err := u.readKeptSegments(ctx, v, from.records, record, one.keptCount)
		if err != nil {
			return domain.TextVersion{}, err
		}
		segments = slices.Concat(kept, segments)
	}
	return u.replaceVersion(ctx, v, record, segments, from.records)
}

func (u *Versions) replaceVersion(
	ctx context.Context, v domain.Vault, record text.Record, segments []domain.TextSegment, records []text.Record,
) (domain.TextVersion, error) {
	path, id := record.Version.Path, record.Version.GetID()
	files, err := u.texts.records.files.Open(v)
	if err != nil {
		return domain.TextVersion{}, err
	}
	name, err := files.WriteTextFile(ctx, record, segments)
	if err != nil {
		return domain.TextVersion{}, fmt.Errorf("write the text %s of %s: %w", id, path, err)
	}
	saved, err := u.texts.records.takeFile(ctx, v, name, path)
	if err != nil {
		return domain.TextVersion{}, fmt.Errorf("save version %s of %s: %w", id, path, err)
	}
	if err := u.setLost(ctx, v, saved); err != nil {
		return domain.TextVersion{}, err
	}
	replaced := slices.DeleteFunc(slices.Clone(records), func(one text.Record) bool {
		isWholeKept := record.Version.IsPartial && !one.Version.IsPartial
		return one.Version.GetID() != id || one.Root != record.Root || one.Version.File == name || isWholeKept
	})
	if err := u.texts.records.deleteRecords(ctx, v, replaced); err != nil {
		return domain.TextVersion{}, err
	}
	if err := u.reportRecords(ctx, v, saved); err != nil {
		return domain.TextVersion{}, err
	}
	if !record.Version.IsPartial {
		u.changes.ReportTextFiles(v.ID)
	}
	return saved.Version, nil
}

func (u *Versions) setLost(ctx context.Context, v domain.Vault, saved text.Record) error {
	if saved.Version.Path != "" {
		return nil
	}
	lost, err := u.texts.records.stores.OpenLostVersions(v)
	if err != nil {
		return err
	}
	return lost.SetVersionLost(ctx, saved.Version.File, u.clock.Now())
}

func (u *Versions) reportRecords(ctx context.Context, v domain.Vault, records ...text.Record) error {
	reader, err := u.texts.records.stores.OpenVersionReader(v)
	if err != nil {
		return err
	}
	paths, err := listRecordPaths(ctx, reader, records)
	if err != nil {
		return err
	}
	for _, one := range records {
		if one.Version.Path != "" {
			paths = append(paths, one.Version.Path)
		}
	}
	slices.Sort(paths)
	for _, path := range slices.Compact(paths) {
		u.changes.report(ctx, v, path)
	}
	return nil
}

func (u *Versions) readKeptSegments(
	ctx context.Context, v domain.Vault, records []text.Record, record text.Record, count int,
) ([]domain.TextSegment, error) {
	partial := slices.DeleteFunc(slices.Clone(records), func(one text.Record) bool {
		return !one.Version.IsPartial || one.Root != record.Root
	})
	stored := text.ChooseRecords(partial)
	previous := indexOf(stored, record.Version.GetID())
	if previous < 0 {
		stored = text.ChooseRecords(records)
		previous = indexOf(stored, record.Version.GetID())
	}
	if previous < 0 || count < 0 {
		return nil, fmt.Errorf("%w: it keeps %d segments of no version", text.ErrInvalidVersion, count)
	}
	files, err := u.texts.records.files.Open(v)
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

// DeleteVersion deletes the version of the file at the path, whichever plugin made it: its record and
// its text. The listener is notified that the file's versions changed. A version
// the file does not have is ErrInvalidVersion.
func (u *Versions) DeleteVersion(ctx context.Context, v domain.Vault, path string, id domain.TextVersionID) error {
	contentHash, err := u.texts.records.findVersionedHash(ctx, v, path)
	if err != nil {
		return err
	}
	records, err := u.texts.records.listRecords(ctx, v, path, contentHash)
	if err != nil {
		return err
	}
	records = slices.DeleteFunc(records, func(one text.Record) bool { return one.Version.GetID() != id })
	if len(records) == 0 {
		return fmt.Errorf("%w: %s has no version %s", text.ErrInvalidVersion, path, id)
	}
	if err := u.texts.records.deleteRecords(ctx, v, records); err != nil {
		return err
	}
	u.changes.ReportTextFiles(v.ID)
	return u.reportRecords(ctx, v, records...)
}

// DeletePluginVersions deletes every version a plugin made in a vault with its text,
// after the data of the plugin was deleted, and reports each file whose versions changed.
func (u *Versions) DeletePluginVersions(ctx context.Context, v domain.Vault, pluginID string) error {
	reader, err := u.texts.records.stores.OpenVersionReader(v)
	if err != nil {
		return err
	}
	records, err := reader.ListVersionsUnder(ctx, "")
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
	if err := u.texts.records.deleteRecords(ctx, v, records); err != nil {
		return fmt.Errorf("delete the versions of %s: %w", pluginID, err)
	}
	for _, path := range paths {
		u.changes.report(ctx, v, path)
	}
	u.changes.ReportTextFiles(v.ID)
	return nil
}

// editPrefix starts the key of a version created by editing another version.
const editPrefix = "edit-"

// CreateEdit records a user's edit as a new version derived from its source, made by the plugin the user edits
// in. The new version is the newest, and live while its chain is valid.
func (u *Versions) CreateEdit(ctx context.Context, v domain.Vault, edit text.Edit) (domain.TextVersion, error) {
	versions, _, err := u.texts.records.listFileVersions(ctx, v, edit.Path)
	if err != nil {
		return domain.TextVersion{}, err
	}
	i := slices.IndexFunc(versions, func(one domain.TextVersion) bool { return one.GetID() == edit.Source })
	if i < 0 {
		return domain.TextVersion{}, fmt.Errorf("%w: version %s of %s", text.ErrNoText, edit.Source, edit.Path)
	}
	source := versions[i]
	segments := slices.Clone(edit.Segments)
	for i := range segments {
		segments[i].LineConfidence = nil
	}
	return u.saveVersion(ctx, v, newVersion{segments: segments, version: domain.TextVersion{
		Path: edit.Path, PluginID: edit.PluginID, Key: editPrefix + strconv.FormatInt(u.clock.Now().UnixNano(), 36),
		Source: source.GetID(), Kind: source.Kind, InputHash: source.TextHash,
	}})
}

func indexOf(records []text.Record, id domain.TextVersionID) int {
	return slices.IndexFunc(records, func(one text.Record) bool { return one.Version.GetID() == id })
}
