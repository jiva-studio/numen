package text

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

const (
	// DataID is the id of the texts among the data of a vault that the application declares.
	DataID = "texts"
	// FilesFolder is the folder of the service folder of a vault that holds one file for each text version.
	FilesFolder = "texts"
	// FileFormat is the format of a file of a text this build writes. A file of a later one is not read.
	FileFormat = 1

	// WholeExtension ends the name of the file of a whole text, which the application declares as data of the vault.
	WholeExtension = ".text.gz"
	// PartialExtension ends the name of the file of a partial text, which stays on the device that makes it.
	PartialExtension = ".partial.gz"
)

var (
	ErrNewerFile   = errors.New("the file of the text was written by a newer version of the application")
	ErrDamagedFile = errors.New("the file of the text is damaged")
)

// Root is what a text version was made from in the end, through the versions between: the content of a file by its
// size and hash, or a property of a note.
type Root struct {
	Size     int64
	Hash     string
	Property domain.TextSourceProperty
}

// IsProperty reports whether the root is a property of a note.
func (r Root) IsProperty() bool { return r.Property.Key != "" }

// Record is one file of a text version as the index holds it. The path of the version is the file of the vault the
// text is filed at, and empty while no file of the vault has its root. FileSize and FileTime are those of the file of
// the text when it was read.
type Record struct {
	Version   domain.TextVersion
	Root      Root
	WriteTime time.Time
	FileSize  int64
	FileTime  time.Time
	// LostTime is when the file the version was filed at was first missed. It is zero for a version that has a file, and
	// for one that waits for a file this device never had.
	LostTime time.Time
}

// CreateFileName returns the name of the file of the record. Records that differ only in their times and in the path
// have one name, so two devices that make one text make one file.
func CreateFileName(r Record) string {
	v := r.Version
	fields := []string{
		v.PluginID, v.Key, string(v.Kind), string(v.Source), v.InputHash, v.TextHash,
		r.Root.Hash, r.Root.Property.Key, r.Root.Property.Value,
	}
	sum := sha256.Sum256([]byte(strings.Join(fields, "\x00")))
	extension := WholeExtension
	if v.IsPartial {
		extension = PartialExtension
	}
	return hex.EncodeToString(sum[:]) + extension
}

// IsFileName reports whether a file of the folder of the texts has the name of the file of a text.
func IsFileName(name string) bool {
	stem, isWhole := strings.CutSuffix(name, WholeExtension)
	if !isWhole {
		var isPartial bool
		if stem, isPartial = strings.CutSuffix(name, PartialExtension); !isPartial {
			return false
		}
	}
	raw, err := hex.DecodeString(stem)
	return err == nil && len(raw) == sha256.Size && stem == strings.ToLower(stem)
}

// ChooseRecords returns one record for each version of the records of one root, in their order. Two devices can make
// different texts under one key: a whole text is chosen before a partial one, then the one the newest version above it was
// made from, then the latest.
func ChooseRecords(records []Record) []Record {
	chosen := map[domain.TextVersionID]Record{}
	for _, one := range records {
		id := one.Version.GetID()
		other, isKnown := chosen[id]
		if !isKnown || isPreferred(one, other, records) {
			chosen[id] = one
		}
	}
	return slices.DeleteFunc(slices.Clone(records), func(one Record) bool {
		return chosen[one.Version.GetID()].Version.File != one.Version.File
	})
}

func isPreferred(one, other Record, records []Record) bool {
	if one.Version.IsPartial != other.Version.IsPartial {
		return other.Version.IsPartial
	}
	if c := getDependentTime(one, records).Compare(getDependentTime(other, records)); c != 0 {
		return c > 0
	}
	if c := one.WriteTime.Compare(other.WriteTime); c != 0 {
		return c > 0
	}
	return one.Version.File > other.Version.File
}

func getDependentTime(source Record, records []Record) time.Time {
	var latest time.Time
	for _, one := range records {
		isAbove := one.Version.Source == source.Version.GetID() && one.Version.InputHash == source.Version.TextHash
		if isAbove && one.WriteTime.After(latest) {
			latest = one.WriteTime
		}
	}
	return latest
}
