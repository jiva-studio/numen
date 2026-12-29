package derivedfile

import (
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path"

	"github.com/jiva-studio/numen/libs/shared/note/domain"
	"github.com/jiva-studio/numen/libs/shared/note/textfile"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/text"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultconfig"
	"github.com/jiva-studio/numen/libs/core/kernel/port/textport"
)

// TextStores opens the files of the texts of a vault, `.numen/texts/<name>`: compressed JSON Lines, the header of the
// text and one line for each segment.
// Decoded keeps the segments of the files read last; nil keeps none.
type TextStores struct {
	Options vaultconfig.Options
	Decoded *DecodedTexts
}

// Open is the files of the texts of one vault.
func (s TextStores) Open(v domain.Vault) (textport.TextFiles, error) {
	return textFiles{vault: v, files: DataFiles{Options: s.Options}, decoded: s.Decoded}, nil
}

type textFiles struct {
	vault   domain.Vault
	files   DataFiles
	decoded *DecodedTexts
}

func getTextPath(name string) string { return text.FilesFolder + "/" + name }

func checkTextName(name string) error {
	if !text.IsFileName(name) {
		return fmt.Errorf("%w: %q is no file of a text", text.ErrNoText, name)
	}
	return nil
}

func (f textFiles) ListTextFiles(ctx context.Context) ([]domain.FileStat, error) {
	found, err := f.files.List(ctx, f.vault, text.FilesFolder)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	out := make([]domain.FileStat, 0, len(found))
	for _, one := range found {
		one.Path = path.Base(one.Path)
		if text.IsFileName(one.Path) {
			out = append(out, one)
		}
	}
	return out, nil
}

func (f textFiles) ReadTextRecord(ctx context.Context, name string) (_ text.Record, err error) {
	file, err := f.open(ctx, name)
	if err != nil {
		return text.Record{}, err
	}
	defer func() { err = errors.Join(err, file.Close()) }()
	stat, err := f.files.Stat(ctx, f.vault, getTextPath(name))
	if err != nil {
		return text.Record{}, err
	}
	unpacked, err := gzip.NewReader(file)
	if err != nil {
		return text.Record{}, fmt.Errorf("%w: %s: %w", text.ErrDamagedFile, name, err)
	}
	record, _, err := readTextHeader(unpacked, name)
	if err != nil {
		return text.Record{}, err
	}
	record.FileSize, record.FileTime = stat.Size, stat.ModTime
	return record, nil
}

func (f textFiles) ReadTextFile(ctx context.Context, name string) (_ text.File, err error) {
	file, err := f.open(ctx, name)
	if err != nil {
		return text.File{}, err
	}
	defer func() { err = errors.Join(err, file.Close()) }()
	raw, err := readTextLines(file, name)
	if err != nil {
		return text.File{}, err
	}
	hash := domain.HashContent(raw)
	if segments, ok := f.decoded.get(hash); ok {
		return text.File{Segments: segments, TextHash: hash}, nil
	}
	segments, err := textfile.Decode(raw)
	if err != nil {
		return text.File{}, fmt.Errorf("%w: %s: %w", text.ErrDamagedFile, name, err)
	}
	f.decoded.put(hash, segments)
	return text.File{Segments: segments, TextHash: hash}, nil
}

func readTextLines(file io.Reader, name string) ([]byte, error) {
	unpacked, err := gzip.NewReader(file)
	if err != nil {
		return nil, fmt.Errorf("%w: %s: %w", text.ErrDamagedFile, name, err)
	}
	_, lines, err := readTextHeader(unpacked, name)
	if err != nil {
		return nil, err
	}
	raw, err := io.ReadAll(lines)
	if err != nil {
		return nil, fmt.Errorf("%w: %s: %w", text.ErrDamagedFile, name, err)
	}
	return raw, nil
}

func (f textFiles) WriteTextFile(ctx context.Context, record text.Record, segments []domain.TextSegment) (string, error) {
	lines, err := textfile.Encode(segments)
	if err != nil {
		return "", err
	}
	record.Version.TextHash = domain.HashContent(lines)
	name := text.CreateFileName(record)
	if stored, err := f.ReadTextFile(ctx, name); err == nil && stored.TextHash == record.Version.TextHash {
		return name, nil
	}
	var packed bytes.Buffer
	if err := writeTextLines(&packed, record, lines); err != nil {
		return "", err
	}
	if err := f.files.Write(ctx, f.vault, getTextPath(name), &packed); err != nil {
		return "", err
	}
	return name, nil
}

func (f textFiles) DeleteTextFile(ctx context.Context, name string) error {
	if err := checkTextName(name); err != nil {
		return err
	}
	if err := f.files.Remove(ctx, f.vault, getTextPath(name)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

func (f textFiles) open(ctx context.Context, name string) (io.ReadSeekCloser, error) {
	if err := checkTextName(name); err != nil {
		return nil, err
	}
	file, err := f.files.Open(ctx, f.vault, getTextPath(name))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("%w: %s", text.ErrNoText, name)
	}
	return file, err
}
