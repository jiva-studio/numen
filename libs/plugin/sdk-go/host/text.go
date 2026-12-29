package host

import (
	"context"
	"errors"
	"fmt"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
)

var (
	// ErrInvalidVersion is what a put gets for a version with no key or no kind, a source that is no other
	// version of the vault, a source property given with a source or a source hash, a source hash that is not
	// the one of the file as it is now with no size of the content it is the hash of, or more kept segments than the
	// version has.
	ErrInvalidVersion = errors.New("host: the version is not valid")
	// ErrNotOwner is what a call gets for a version of another plugin, or from a plugin that is not
	// enabled.
	ErrNotOwner = errors.New("host: the version is not the plugin's")
)

// TextPut is one text version of a plugin, which the host keeps with its text. The text is the first
// KeptSegmentCount segments of the version the plugin has under the key, and Segments after them.
// IsPartial marks a text the plugin has not finished: it stays on this device.
// A version has one root: Source (InputHash is its TextHash), SourceProperty (no
// Source or InputHash; live while the note holds the property's key as that string),
// or neither (InputHash is HashContent of the file and InputSize its size in bytes). A
// version made from a file belongs to its content: where the file was moved, deleted or changed while the
// plugin worked, the host files the version at the file that has the content, or keeps it until one turns up.
type TextPut struct {
	Path             string
	Key              string
	Source           domain.TextVersionID
	SourceProperty   domain.TextSourceProperty
	Kind             domain.TextKind
	InputHash        string
	InputSize        int64
	KeptSegmentCount int
	Segments         []domain.TextSegment
	IsPartial        bool
}

// TextVersionList is the versions of a file and the one the host shows, which is empty where none is live.
type TextVersionList struct {
	Versions []domain.TextVersion
	Live     domain.TextVersionID
}

// TextRange is a ranged read of a version: the segments that cover the range, each truncated to it, where
// the first begins in the whole text, and the bytes of the whole text.
type TextRange struct {
	Segments []domain.TextSegment
	Start    int
	Size     int
}

// TextPage is one page of a version's segments. An empty NextCursor is the last page.
type TextPage struct {
	Segments   []domain.TextSegment
	NextCursor string
}

// TextVersions records the text versions of a plugin in the vault the host shows. TextClient records
// them through HostTextService. A plugin that works another vault than the shown one calls With on
// TextClient and keeps the narrow interface of the calls it needs on the result.
type TextVersions interface {
	// PutVersion records a version of the plugin with its text, or replaces the one it has under the key,
	// and reindexes the file.
	PutVersion(ctx context.Context, params TextPut) (domain.TextVersion, error)
	// ListVersions is the versions of a file and which of them is live.
	ListVersions(ctx context.Context, path string) (TextVersionList, error)
}

// TextReader reads the segments of the text versions of the vault.
type TextReader interface {
	// ReadText is one page of any version's segments, or ErrNotExist.
	ReadText(ctx context.Context, path string, id domain.TextVersionID, cursor string) (TextPage, error)
	// ReadTextRange returns the segments of a version that cover length bytes of its whole text from start,
	// truncated at whole characters. A length of zero reads to the end.
	ReadTextRange(ctx context.Context, path string, id domain.TextVersionID, start, length int) (TextRange, error)
}

// errRepeatedCursor is a text that returned a page with the cursor it was requested with.
var errRepeatedCursor = errors.New("host: the same page was returned twice")

// ReadWholeText is every page of a version's segments, joined.
func ReadWholeText(ctx context.Context, texts TextReader, version domain.TextVersion) (domain.VersionText, error) {
	var segments []domain.TextSegment
	cursor := ""
	for {
		page, err := texts.ReadText(ctx, version.Path, version.GetID(), cursor)
		if err != nil {
			return domain.VersionText{}, err
		}
		segments = append(segments, page.Segments...)
		if page.NextCursor == "" {
			return domain.NewVersionText(version, segments), nil
		}
		if page.NextCursor == cursor {
			return domain.VersionText{}, fmt.Errorf("read %s of %s: %w", version.GetID(), version.Path, errRepeatedCursor)
		}
		cursor = page.NextCursor
	}
}
