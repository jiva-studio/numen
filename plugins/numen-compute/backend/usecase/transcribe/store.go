package transcribe

import (
	"context"
	"errors"
	"strings"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/domain/transcript"
)

// fileExtension ends the name of a transcript in the plugin's folder: `<hash of the recording>.jsonl`.
const fileExtension = ".jsonl"

// Vault is where the transcripts of one vault are kept: the plugin's folder in its store, its text
// versions and the format of the selectors of the transcripts.
type Vault struct {
	Folder Folder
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
	if version.PluginID == PluginID {
		return version.File == version.Key+fileExtension
	}
	return version.Kind == textKind
}

// job is one recording being transcribed. The transcript is kept under key: the hash of the bytes and the language.
type job struct {
	path  string
	hash  string
	key   string
	vault Vault
}

func (j job) getFileName() string { return j.key + fileExtension }

func (j job) hasTranscript(ctx context.Context) (bool, error) {
	_, err := j.vault.Folder.Read(ctx, j.getFileName())
	if errors.Is(err, host.ErrNotExist) {
		return false, nil
	}
	return err == nil, err
}

func (j job) putKeptVersion(ctx context.Context) (bool, error) {
	isKept, err := j.hasTranscript(ctx)
	if err != nil || !isKept {
		return false, err
	}
	return true, j.putVersionOnce(ctx)
}

func (j job) putVersionOnce(ctx context.Context) error {
	listing, err := j.vault.Texts.ListVersions(ctx, j.path)
	if err != nil {
		return err
	}
	for _, version := range listing.Versions {
		if version.Key == j.key && version.PluginID == PluginID && version.File == j.getFileName() {
			return nil
		}
	}
	return j.putVersion(ctx)
}

func (j job) putVersion(ctx context.Context) error {
	_, err := j.vault.Texts.PutVersion(ctx, host.TextPut{
		Path: j.path, Key: j.key, Source: "", SourceProperty: domain.TextSourceProperty{}, Kind: textKind, InputHash: j.hash, File: j.getFileName(),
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
