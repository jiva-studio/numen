// Package domain exposes the note domain types of the notes library to plugins.
package domain

import (
	"time"

	notesdomain "github.com/jiva-studio/numen/libs/shared/note/domain"
)

type Vault = notesdomain.Vault
type VaultID = notesdomain.VaultID
type FileStat = notesdomain.FileStat
type SourceKind = notesdomain.SourceKind
type FileID = notesdomain.FileID
type Note = notesdomain.Note
type NoteRef = notesdomain.NoteRef
type NoteType = notesdomain.NoteType
type ResolvedLink = notesdomain.ResolvedLink
type Link = notesdomain.Link
type Address = notesdomain.Address
type LinkRole = notesdomain.LinkRole
type LinkMarker = notesdomain.LinkMarker
type VaultProblem = notesdomain.VaultProblem
type MoveResult = notesdomain.MoveResult
type TextVersion = notesdomain.TextVersion
type TextVersionID = notesdomain.TextVersionID
type TextKind = notesdomain.TextKind
type TextSourceProperty = notesdomain.TextSourceProperty
type TextSegment = notesdomain.TextSegment
type LineConfidence = notesdomain.LineConfidence

// Selector locates a segment of a text version in its file, as a JSON object. The key page is the PDF
// page counted from 1, cfi the EPUB canonical fragment identifier, and t the span of a recording,
// [from, to] in seconds. Other keys may be present and are ignored.
type Selector = notesdomain.Selector
type VersionText = notesdomain.VersionText
type ByteRange = notesdomain.ByteRange

const (
	KindFile       = notesdomain.KindFile
	KindNote       = notesdomain.KindNote
	NoteExtension  = notesdomain.NoteExtension
	TypeNote       = notesdomain.TypeNote
	RoleParent     = notesdomain.RoleParent
	RoleChild      = notesdomain.RoleChild
	RoleJump       = notesdomain.RoleJump
	RoleRef        = notesdomain.RoleRef
	RoleAttachment = notesdomain.RoleAttachment
	MarkerNone     = notesdomain.MarkerNone
	MarkerArrow    = notesdomain.MarkerArrow
	SchemeName     = notesdomain.SchemeName
	SchemeNote     = notesdomain.SchemeNote
	CheckParse     = notesdomain.CheckParse
)

var ErrInvalidName = notesdomain.ErrInvalidName

func GetBasename(path string) string { return notesdomain.GetBasename(path) }

// CountConflictMarks returns how many conflict marks end the name of a file. A conflict copy has one more than its note.
func CountConflictMarks(filePath string) int { return notesdomain.CountConflictMarks(filePath) }

// GetConflictCopyPath returns the path of the copy with this number that keeps the other version of a file, beside the
// file, and false when the name or the folder leaves no room for the day.
func GetConflictCopyPath(filePath string, day time.Time, number int) (string, bool) {
	return notesdomain.GetConflictCopyPath(filePath, day, number)
}

func ParseAddress(raw string) Address { return notesdomain.ParseAddress(raw) }

func IsKnownRole(r LinkRole) bool { return notesdomain.IsKnownRole(r) }

func IsWritableMarker(m LinkMarker) bool { return notesdomain.IsWritableMarker(m) }

func CreateFilename(title string) (filename string, exact bool, err error) {
	return notesdomain.CreateFilename(title)
}

func NewVersionText(version TextVersion, segments []TextSegment) VersionText {
	return notesdomain.NewVersionText(version, segments)
}

func HashContent(raw []byte) string { return notesdomain.HashContent(raw) }
