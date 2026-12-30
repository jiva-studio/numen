package textversion

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"

	"github.com/jiva-studio/numen/libs/shared/note/domain"
	"github.com/jiva-studio/numen/libs/shared/note/markdown"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/text"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/vault"
	"github.com/jiva-studio/numen/libs/core/kernel/port/vaultport"
)

// vaultRoots finds the texts whose root a file of a vault has by reading the vault and not the index: the index has a file
// that moved at neither path until its move is read.
type vaultRoots struct{ texts *Texts }

// rootMatch reports whether a file has the root, or can have it where the file could not be read.
type rootMatch func(root text.Root) bool

func (u vaultRoots) excludeHeld(ctx context.Context, v domain.Vault, records []text.Record) ([]text.Record, error) {
	reader, err := u.texts.records.readers.Open(v)
	if err != nil {
		return nil, err
	}
	stats, isWhole, err := walkRootFiles(ctx, reader, records)
	if err != nil || !isWhole {
		return nil, err
	}
	gone := slices.Clone(records)
	for _, stat := range stats {
		hasRoot, err := u.readRoots(ctx, v, reader, stat, records)
		if err != nil {
			return nil, err
		}
		gone = slices.DeleteFunc(gone, func(one text.Record) bool { return hasRoot(one.Root) })
	}
	return u.excludeWithoutFile(ctx, v, gone)
}

// excludeWithoutFile leaves out the texts whose own file is not in the vault, as when the disk of the vault is not there.
func (u vaultRoots) excludeWithoutFile(ctx context.Context, v domain.Vault, records []text.Record) ([]text.Record, error) {
	files, err := u.texts.records.files.Open(v)
	if err != nil {
		return nil, err
	}
	found, err := files.ListTextFiles(ctx)
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(records, func(one text.Record) bool {
		return !slices.ContainsFunc(found, func(file domain.FileStat) bool { return file.Path == one.Version.File })
	}), nil
}

func walkRootFiles(ctx context.Context, reader vaultport.VaultReader, records []text.Record) ([]domain.FileStat, bool, error) {
	canHave := func(stat domain.FileStat) bool {
		return slices.ContainsFunc(records, func(one text.Record) bool {
			return one.Root.IsProperty() && stat.Kind == domain.KindNote || !one.Root.IsProperty() && one.Root.Size == stat.Size
		})
	}
	isWhole := true
	var stats []domain.FileStat
	err := reader.WalkFiles(vault.WithSkippedFolders(ctx, func(string) { isWhole = false }), func(stat domain.FileStat) error {
		if canHave(stat) {
			stats = append(stats, stat)
		}
		return nil
	})
	return stats, isWhole, err
}

func (u vaultRoots) readRoots(
	ctx context.Context, v domain.Vault, reader vaultport.VaultReader, stat domain.FileStat, records []text.Record,
) (rootMatch, error) {
	isWanted := func(isProperty bool) bool {
		return slices.ContainsFunc(records, func(one text.Record) bool {
			return one.Root.IsProperty() == isProperty && (isProperty || one.Root.Size == stat.Size)
		})
	}
	hash, hasProperty := "", func(domain.TextSourceProperty) bool { return false }
	var err error
	if isWanted(false) {
		if hash, err = u.texts.GetContentHash(ctx, v, stat.Path); err != nil && !errors.Is(err, text.ErrFileUnreadable) {
			return nil, err
		}
	}
	if stat.Kind == domain.KindNote && isWanted(true) {
		if hasProperty, err = readProperties(ctx, reader, stat); err != nil {
			return nil, err
		}
	}
	return func(root text.Root) bool {
		if root.IsProperty() {
			return hasProperty(root.Property)
		}
		return root.Size == stat.Size && (hash == "" || strings.EqualFold(hash, root.Hash))
	}, nil
}

func readProperties(ctx context.Context, reader vaultport.VaultReader, stat domain.FileStat) (func(domain.TextSourceProperty) bool, error) {
	raw, err := reader.Read(ctx, stat.Path)
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if err != nil {
		return func(domain.TextSourceProperty) bool { return true }, nil
	}
	note := markdown.Parse(stat, raw)
	return func(property domain.TextSourceProperty) bool {
		if note.FrontmatterErr != "" {
			return bytes.Contains(raw, []byte(property.Value))
		}
		value, isSet := note.Frontmatter[property.Key]
		return isSet && writeProperty(value) == property.Value
	}, nil
}

func writeProperty(value any) string {
	if written, isText := value.(string); isText {
		return written
	}
	raw, err := json.Marshal(value)
	if err != nil {
		return ""
	}
	return strings.Trim(string(raw), `"`)
}
