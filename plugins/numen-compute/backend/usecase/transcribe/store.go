package transcribe

import (
	"context"
	"strings"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/domain/transcript"
)

// Vault is where the transcripts of one vault are kept: its text versions and the format of the selectors
// of the transcripts.
type Vault struct {
	Texts  host.TextVersions
	Format TextFormat
}

func (v Vault) findDoneVersion(ctx context.Context, path string) (domain.TextVersionID, bool, error) {
	listing, err := v.Texts.ListVersions(ctx, path)
	if err != nil {
		// gomutants:disable-next-line RETURN_TRUE reason="both callers return the error before they read whether the transcript is done"
		return "", false, err
	}
	byID := make(map[domain.TextVersionID]domain.TextVersion, len(listing.Versions))
	for _, version := range listing.Versions {
		byID[version.GetID()] = version
	}
	for id := listing.Live; ; {
		version, isFound := byID[id]
		if !isFound {
			return "", false, nil
		}
		if isTranscript(version) {
			return listing.Live, true, nil
		}
		// gomutants:disable-next-line STATEMENT_REMOVE reason="the live version heads a chain the host checked for cycles, so the walk never meets an id twice"
		delete(byID, id)
		id = version.Source
	}
}

func isTranscript(version domain.TextVersion) bool {
	return version.Kind == textKind
}

// job is one recording being transcribed. The transcript is kept under key: the hash of the bytes and the language.
type job struct {
	path  string
	hash  string
	key   string
	vault Vault
}

func (j job) hasTranscript(ctx context.Context) (bool, error) {
	listing, err := j.vault.Texts.ListVersions(ctx, j.path)
	if err != nil {
		return false, err
	}
	for _, version := range listing.Versions {
		if version.Key == j.key && version.PluginID == PluginID && !version.IsPartial {
			return true, nil
		}
	}
	return false, nil
}

func (j job) putVersion(ctx context.Context, segments []domain.TextSegment) error {
	_, err := j.vault.Texts.PutVersion(ctx, host.TextPut{
		Path: j.path, Key: j.key, Source: "", SourceProperty: domain.TextSourceProperty{}, Kind: textKind, InputHash: j.hash,
		KeptSegmentCount: 0, Segments: segments, IsPartial: false,
	})
	return err
}

func getSegments(format TextFormat, cues []transcript.Cue) ([]domain.TextSegment, error) {
	out := make([]domain.TextSegment, 0, len(cues))
	for _, cue := range cues {
		text := strings.TrimSpace(cue.Text)
		// a timing over nothing is a moment the recording never had
		if text == "" {
			continue
		}
		selector, err := format.EncodeSelector(cue.From, cue.To)
		if err != nil {
			return nil, err
		}
		out = append(out, domain.TextSegment{Text: text + "\n", Heading: "", Selector: selector})
	}
	return out, nil
}
