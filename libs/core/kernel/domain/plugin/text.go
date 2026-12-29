package plugin

import "github.com/jiva-studio/numen/libs/shared/note/domain"

// TextPut is one of the text versions of a plugin. The text is the first KeptSegmentCount segments of the version
// stored under the key, followed by Segments.
type TextPut struct {
	Path           string
	Key            string
	Source         domain.TextVersionID
	SourceProperty domain.TextSourceProperty
	Kind           domain.TextKind
	InputHash      string
	// InputSize is the size of the content InputHash is the hash of.
	InputSize int64

	KeptSegmentCount int
	Segments         []domain.TextSegment
	IsPartial        bool
}

// TextVersionList is the versions of a file and the live one, which is empty
// where none is live.
type TextVersionList struct {
	Versions []domain.TextVersion
	Live     domain.TextVersionID
}

// TextPage is one page of a version's segments. An empty NextCursor is the last page.
type TextPage struct {
	Segments   []domain.TextSegment
	NextCursor string
}

// TextRange is a ranged read of a version: the segments, the start of the first in the whole
// text, and the size of the whole text in bytes.
type TextRange struct {
	Segments []domain.TextSegment
	Start    int
	Size     int
}
