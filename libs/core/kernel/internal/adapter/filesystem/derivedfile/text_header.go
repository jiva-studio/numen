package derivedfile

import (
	"bufio"
	"compress/gzip"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/jiva-studio/numen/libs/shared/note/domain"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/text"
)

// textHeader is the first line of the file of a text. Path is the file of the vault the text was made of, as it was
// named then. Size and Hash are of the content the text was made from, and Property is the property of the note.
type textHeader struct {
	Format    int           `json:"format"`
	Path      string        `json:"path"`
	Size      int64         `json:"size,omitempty"`
	Hash      string        `json:"hash,omitempty"`
	Property  *textProperty `json:"property,omitempty"`
	Plugin    string        `json:"plugin"`
	Key       string        `json:"key"`
	Kind      string        `json:"kind"`
	Source    string        `json:"source,omitempty"`
	InputHash string        `json:"inputHash,omitempty"`
	TextHash  string        `json:"textHash"`
	IsPartial bool          `json:"partial,omitempty"`
	Created   time.Time     `json:"created"`
	Written   time.Time     `json:"written"`
}

type textProperty struct {
	Key   string `json:"key"`
	Value string `json:"value"`
}

func writeTextLines(to io.Writer, record text.Record, lines []byte) error {
	v, root := record.Version, record.Root
	header := textHeader{
		Format: text.FileFormat, Path: v.Path, Size: root.Size, Hash: root.Hash, Plugin: v.PluginID, Key: v.Key, Kind: string(v.Kind),
		Source: string(v.Source), InputHash: v.InputHash, TextHash: v.TextHash, IsPartial: v.IsPartial,
		Created: v.CreateTime.UTC(), Written: record.WriteTime.UTC(),
	}
	if root.IsProperty() {
		header.Property = &textProperty{Key: root.Property.Key, Value: root.Property.Value}
	}
	first, err := json.Marshal(header)
	if err != nil {
		return fmt.Errorf("write the header of a text: %w", err)
	}
	packed := gzip.NewWriter(to)
	_, headErr := packed.Write(append(first, '\n'))
	_, linesErr := packed.Write(lines)
	return errors.Join(headErr, linesErr, packed.Close())
}

func readTextHeader(from io.Reader, name string) (text.Record, io.Reader, error) {
	lines := bufio.NewReader(from)
	first, err := lines.ReadBytes('\n')
	if err != nil {
		return text.Record{}, nil, fmt.Errorf("%w: %s: %w", text.ErrDamagedFile, name, err)
	}
	var header textHeader
	if err := json.Unmarshal(first, &header); err != nil {
		return text.Record{}, nil, fmt.Errorf("%w: %s: %w", text.ErrDamagedFile, name, err)
	}
	if header.Format > text.FileFormat {
		return text.Record{}, nil, fmt.Errorf("%w: %s", text.ErrNewerFile, name)
	}
	record := createRecord(header)
	record.Version.File = name
	if text.CreateFileName(record) != name {
		return text.Record{}, nil, fmt.Errorf("%w: %s has the header of another text", text.ErrDamagedFile, name)
	}
	return record, lines, nil
}

func createRecord(header textHeader) text.Record {
	root := text.Root{Size: header.Size, Hash: header.Hash}
	if header.Property != nil {
		root.Property = domain.TextSourceProperty{Key: header.Property.Key, Value: header.Property.Value}
	}
	version := domain.TextVersion{
		PluginID: header.Plugin, Key: header.Key, Source: domain.TextVersionID(header.Source), Kind: domain.TextKind(header.Kind),
		InputHash: header.InputHash, TextHash: header.TextHash, IsPartial: header.IsPartial, CreateTime: header.Created,
	}
	if version.Source == "" {
		version.SourceProperty = root.Property
	}
	return text.Record{Version: version, Root: root, WriteTime: header.Written}
}
