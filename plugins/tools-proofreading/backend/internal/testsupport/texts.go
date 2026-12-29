package testsupport

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
)

// VersionAddress names a text version of a file.
type VersionAddress struct {
	Path string
	ID   domain.TextVersionID
}

// Texts returns the versions it is given, with their pages by cursor, and records the versions the plugin puts. A put
// returns PutVersionResult and adds nothing to the versions. ListErr, ReadErr and PutErr end the calls. The other
// calls of the reader are not implemented.
type Texts struct {
	host.TextReader
	Versions         map[string]host.TextVersionList
	Pages            map[VersionAddress]map[string]host.TextPage
	Puts             []host.TextPut
	PutVersionResult domain.TextVersion
	ListErr          error
	ReadErr          error
	PutErr           error
}

func NewTexts() *Texts {
	return &Texts{
		TextReader: nil, Versions: map[string]host.TextVersionList{}, Pages: map[VersionAddress]map[string]host.TextPage{},
		Puts: nil, PutVersionResult: domain.TextVersion{}, ListErr: nil, ReadErr: nil, PutErr: nil,
	}
}

// AddLiveVersion adds a version of one page and names it as the live version of its file.
func (t *Texts) AddLiveVersion(version domain.TextVersion, segments []domain.TextSegment) {
	listing := t.Versions[version.Path]
	t.Versions[version.Path] = host.TextVersionList{Versions: append(listing.Versions, version), Live: version.GetID()}
	t.Pages[VersionAddress{Path: version.Path, ID: version.GetID()}] = map[string]host.TextPage{"": {Segments: segments, NextCursor: ""}}
}

// GetPutText returns the segments of the last version the plugin put as JSON, one a line, and nothing where it put none.
func (t *Texts) GetPutText() string {
	if len(t.Puts) == 0 {
		return ""
	}
	var lines strings.Builder
	encoder := json.NewEncoder(&lines)
	encoder.SetEscapeHTML(false)
	for _, segment := range t.Puts[len(t.Puts)-1].Segments {
		err := encoder.Encode(struct {
			Text     string          `json:"text"`
			Heading  string          `json:"heading,omitempty"`
			Selector json.RawMessage `json:"selector,omitempty"`
		}{segment.Text, segment.Heading, json.RawMessage(segment.Selector)})
		if err != nil {
			return err.Error()
		}
	}
	return lines.String()
}

func (t *Texts) ListVersions(ctx context.Context, path string) (host.TextVersionList, error) {
	if err := ctx.Err(); err != nil {
		return host.TextVersionList{}, err
	}
	if t.ListErr != nil {
		return host.TextVersionList{}, t.ListErr
	}
	return t.Versions[path], nil
}

// ReadText returns the page at the cursor, and ErrNotExist for a version or a cursor with no page.
func (t *Texts) ReadText(ctx context.Context, path string, id domain.TextVersionID, cursor string) (host.TextPage, error) {
	if err := ctx.Err(); err != nil {
		return host.TextPage{}, err
	}
	if t.ReadErr != nil {
		return host.TextPage{}, t.ReadErr
	}
	page, isThere := t.Pages[VersionAddress{Path: path, ID: id}][cursor]
	if !isThere {
		return host.TextPage{}, host.ErrNotExist
	}
	return page, nil
}

func (t *Texts) PutVersion(ctx context.Context, params host.TextPut) (domain.TextVersion, error) {
	if err := ctx.Err(); err != nil {
		return domain.TextVersion{}, err
	}
	if t.PutErr != nil {
		return domain.TextVersion{}, t.PutErr
	}
	t.Puts = append(t.Puts, params)
	return t.PutVersionResult, nil
}
