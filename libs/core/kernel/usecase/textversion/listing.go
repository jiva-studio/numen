package textversion

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/jiva-studio/numen/libs/shared/note/domain"
	"github.com/jiva-studio/numen/libs/shared/note/edit"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/text"
	"github.com/jiva-studio/numen/libs/core/kernel/port/vaultport"
)

// live finds the live version of a file among its versions.
type live struct {
	files   TextFileStores
	readers vaultport.VaultReaders
}

type liveMatch struct {
	version          domain.TextVersion
	hasLive          bool
	isPartialMissing bool
}

func (u live) find(
	ctx context.Context, v domain.Vault, path string, versions []domain.TextVersion, contentHash string,
) (domain.TextVersion, bool, error) {
	if len(versions) == 0 {
		return domain.TextVersion{}, false, nil
	}
	properties, err := u.readSourceProperties(ctx, v, path, versions)
	if err != nil {
		return domain.TextVersion{}, false, err
	}
	match, err := u.checkFiles(ctx, v, versions, contentHash, properties)
	return match.version, match.hasLive, err
}

func (u live) checkFiles(
	ctx context.Context, v domain.Vault, versions []domain.TextVersion, contentHash string, properties map[string]any,
) (liveMatch, error) {
	files, err := u.files.Open(v)
	if err != nil {
		return liveMatch{}, err
	}
	var match liveMatch
	match.version, match.hasLive = domain.FindLiveVersion(versions, contentHash, properties, func(version domain.TextVersion) bool {
		record, err := files.ReadTextRecord(ctx, version.File)
		if version.IsPartial && errors.Is(err, text.ErrNoText) {
			match.isPartialMissing = true
		}
		return err == nil && record.Version.TextHash == version.TextHash
	})
	return match, nil
}

func (u live) readSourceProperties(
	ctx context.Context, v domain.Vault, path string, versions []domain.TextVersion,
) (map[string]any, error) {
	if !slices.ContainsFunc(versions, domain.TextVersion.IsFromProperty) {
		return nil, nil
	}
	reader, err := u.readers.Open(v)
	if err != nil {
		return nil, fmt.Errorf("read the properties of %s: %w", path, err)
	}
	_, properties, err := edit.ReadHead(ctx, reader, path)
	if err != nil {
		return nil, fmt.Errorf("read the properties of %s: %w", path, err)
	}
	return properties, nil
}

// ListVersions returns the versions of a file and the live one, evaluated for
// the file content identified by contentHash.
func (u *Texts) ListVersions(ctx context.Context, v domain.Vault, path, contentHash string) (plugin.TextVersionList, error) {
	versions, err := u.records.listContentVersions(ctx, v, path, contentHash)
	if err != nil {
		return plugin.TextVersionList{}, err
	}
	listing := plugin.TextVersionList{Versions: versions}
	live, ok, err := u.live.find(ctx, v, path, versions, contentHash)
	if err != nil {
		return plugin.TextVersionList{}, err
	}
	if ok {
		listing.Live = live.GetID()
	}
	return listing, nil
}

// ListFileVersions lists the versions of a file of the vault and names the live one for the file's
// current content.
func (u *Texts) ListFileVersions(ctx context.Context, v domain.Vault, path string) (plugin.TextVersionList, error) {
	contentHash, err := u.records.findVersionedHash(ctx, v, path)
	if errors.Is(err, text.ErrFileUnreadable) {
		return plugin.TextVersionList{}, fmt.Errorf("%w: %w", text.ErrNoText, err)
	}
	if err != nil {
		return plugin.TextVersionList{}, err
	}
	return u.ListVersions(ctx, v, path, contentHash)
}

// ListTargetVersions lists the versions of the file at the path as the when variable target.versions
// holds them, each marked valid where its source chain still matches the file, and the live one.
func (u *Texts) ListTargetVersions(ctx context.Context, v domain.Vault, path string) ([]plugin.TargetVersion, error) {
	targets, isPartialMissing, err := u.readTargetVersions(ctx, v, path)
	// A new batch can replace the partial file between the index read and the file check.
	if isPartialMissing {
		targets, _, err = u.readTargetVersions(ctx, v, path)
	}
	return targets, err
}

func (u *Texts) readTargetVersions(ctx context.Context, v domain.Vault, path string) ([]plugin.TargetVersion, bool, error) {
	versions, contentHash, err := u.records.listFileVersions(ctx, v, path)
	if err != nil || len(versions) == 0 {
		return []plugin.TargetVersion{}, false, err
	}
	properties, err := u.live.readSourceProperties(ctx, v, path, versions)
	if err != nil {
		return nil, false, err
	}
	match, err := u.live.checkFiles(ctx, v, versions, contentHash, properties)
	if err != nil {
		return nil, false, err
	}
	out := make([]plugin.TargetVersion, 0, len(versions))
	for _, one := range versions {
		out = append(out, plugin.TargetVersion{
			Kind: string(one.Kind), PluginID: one.PluginID, IsLive: match.hasLive && one.GetID() == match.version.GetID(),
			IsValid: domain.IsChainValid(versions, one.GetID(), contentHash, properties),
		})
	}
	return out, match.isPartialMissing, nil
}

// IsTextSource reports whether the index keeps the text of the file: it has text versions. So does a file that
// cannot be read, until its content is known.
func (u *Texts) IsTextSource(ctx context.Context, v domain.Vault, path string) (bool, error) {
	versions, _, err := u.records.listFileVersions(ctx, v, path)
	if errors.Is(err, text.ErrFileUnreadable) {
		return true, nil
	}
	return len(versions) > 0, err
}
