package transfer

import (
	"bytes"
	"path"
	"slices"
	"strings"
)

// Table is the file records of one vault while a pull changes them.
type Table struct {
	list []FileRecord
}

// NewTable returns the table over the records of the vault.
func NewTable(list []FileRecord) *Table {
	return &Table{list: list}
}

// Get returns the record of the file, and false when the vault holds none.
func (t *Table) Get(fileID []byte) (FileRecord, bool) {
	at := slices.IndexFunc(t.list, func(one FileRecord) bool { return bytes.Equal(one.FileID, fileID) })
	if at < 0 {
		return FileRecord{}, false
	}
	return t.list[at], true
}

// Set adds the record or replaces the record of its file.
func (t *Table) Set(record FileRecord) {
	at := slices.IndexFunc(t.list, func(one FileRecord) bool { return bytes.Equal(one.FileID, record.FileID) })
	if at < 0 {
		t.list = append(t.list, record)
		return
	}
	t.list[at] = record
}

// Remove drops the record of the file.
func (t *Table) Remove(fileID []byte) {
	t.list = slices.DeleteFunc(t.list, func(one FileRecord) bool { return bytes.Equal(one.FileID, fileID) })
}

// List returns the records.
func (t *Table) List() []FileRecord {
	return t.list
}

// CountInFolder returns how many records lie under the folder.
func (t *Table) CountInFolder(folder string) int {
	count := 0
	for _, record := range t.list {
		if strings.HasPrefix(record.Path, folder+"/") {
			count++
		}
	}
	return count
}

// MoveFolder moves every record under the folder from to the folder to.
func (t *Table) MoveFolder(from, to string) {
	t.list = slices.Clone(t.list)
	for i, record := range t.list {
		if rest, isUnder := strings.CutPrefix(record.Path, from+"/"); isUnder {
			t.list[i].Path = path.Join(to, rest)
		}
	}
}

// IsMetadataOnly reports whether a revision with the blob and the content hash keeps the blob and the content of the
// record, so it changes only the metadata of the file.
func IsMetadataOnly(record FileRecord, blobID []byte, hash string) bool {
	return len(record.BlobID) > 0 && bytes.Equal(blobID, record.BlobID) && hash == record.BaseHash
}

// GetBases returns the base hash of each record by its path.
func GetBases(records []FileRecord) map[string]string {
	bases := make(map[string]string, len(records))
	for _, record := range records {
		bases[record.Path] = record.BaseHash
	}
	return bases
}
