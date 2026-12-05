package snapshot

import (
	"crypto/sha256"
	"slices"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/todos/backend/index"
	"github.com/jiva-studio/numen/plugins/todos/backend/ports"
	"github.com/jiva-studio/numen/plugins/todos/backend/todo"
)

type statRecord struct {
	Path    string    `json:"path"`
	Kind    string    `json:"kind"`
	Size    int64     `json:"size"`
	ModTime time.Time `json:"modTime"`
	FileID  uint64    `json:"fileId"`
	Hash    string    `json:"hash"`
	Version uint64    `json:"version"`
}

type noteRecord struct {
	Stat         statRecord  `json:"stat"`
	Hash         []byte      `json:"hash"`
	Tasks        []todo.Task `json:"tasks"`
	Tags         []string    `json:"tags"`
	IsUnreadable bool        `json:"isUnreadable"`
}

type record struct {
	Cursor host.FileChangeCursor `json:"cursor"`
	Notes  map[string]noteRecord `json:"notes"`
}

func buildRecord(snapshot ports.Snapshot) record {
	notes := make(map[string]noteRecord, len(snapshot.Entries))
	for path, one := range snapshot.Entries {
		notes[path] = noteRecord{
			Stat:         buildStatRecord(one.Stat),
			Hash:         slices.Clone(one.Hash[:]),
			Tasks:        slices.Clone(one.Tasks),
			Tags:         slices.Clone(one.Tags),
			IsUnreadable: one.IsUnreadable,
		}
	}
	return record{Cursor: snapshot.Cursor, Notes: notes}
}

func buildSnapshot(saved record) ports.Snapshot {
	entries := make(map[string]index.Entry, len(saved.Notes))
	for path, one := range saved.Notes {
		entry := index.Entry{Stat: buildFileStat(one.Stat), Hash: [sha256.Size]byte{}, Tasks: one.Tasks, Tags: one.Tags, IsUnreadable: one.IsUnreadable}
		copy(entry.Hash[:], one.Hash)
		entries[path] = entry
	}
	return ports.Snapshot{Cursor: saved.Cursor, Entries: entries}
}

func buildStatRecord(stat domain.FileStat) statRecord {
	return statRecord{
		Path: stat.Path, Kind: string(stat.Kind), Size: stat.Size, ModTime: stat.ModTime,
		FileID: uint64(stat.FileID), Hash: stat.Hash, Version: stat.Version,
	}
}

func buildFileStat(stat statRecord) domain.FileStat {
	return domain.FileStat{
		Path: stat.Path, Kind: domain.SourceKind(stat.Kind), Size: stat.Size, ModTime: stat.ModTime,
		FileID: domain.FileID(stat.FileID), Hash: stat.Hash, Version: stat.Version,
	}
}
