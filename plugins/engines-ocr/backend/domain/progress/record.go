// Package progress holds the record of a recognition that has not ended.
package progress

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
)

// TextKind labels the text versions the plugin creates.
const TextKind domain.TextKind = "recognition"

// RecordSuffix ends the file name of every progress record.
const RecordSuffix = ".progress.json"

// Record is the progress of a recognition that has not ended, kept in the plugin's folder of the
// vault's store between batches: the content it reads, what reads it, the text of each page read
// so far, and the reason the last run over that content failed. A recognition stopped part way takes
// it up again where it stopped. The record is deleted once the version is put, so the folder holds
// only the version file of a recognized path.
type Record struct {
	Path      string
	InputHash string
	Recipe    string
	PageCount int
	Pages     [][]Part
	Failure   string
}

// Part is one run of a page's text and the rectangles it was read from, in fractions of the page.
type Part struct {
	Text    string
	Rects   [][4]float32
	Section string
}

// GetRecordName is the name of the file that keeps the record of the file at path.
func GetRecordName(path string) string {
	sum := sha256.Sum256([]byte(path))
	return hex.EncodeToString(sum[:]) + RecordSuffix
}

// IsRecordName reports whether name is the file name of a progress record.
func IsRecordName(name string) bool {
	return strings.HasSuffix(name, RecordSuffix)
}

// GetVersionName is the name of the file that keeps the text version of the file at path.
func GetVersionName(path string) string {
	sum := sha256.Sum256([]byte(path))
	return hex.EncodeToString(sum[:]) + ".jsonl"
}

// IsFor reports whether the record was made from the same content with the same recipe.
func (r *Record) IsFor(inputHash, recipe string) bool {
	return r != nil && r.InputHash == inputHash && r.Recipe == recipe
}

// HasFailed reports whether the last run over the same content failed.
func (r *Record) HasFailed(inputHash string) bool {
	return r != nil && r.Failure != "" && r.InputHash == inputHash
}
