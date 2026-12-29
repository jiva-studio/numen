package transcribe

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/domain/transcript"
)

// Folder is the plugin's folder of the store of a vault. The answer of the server is in it from the moment it came until
// the host has the transcript.
type Folder interface {
	Read(ctx context.Context, name string) ([]byte, error)
	Write(ctx context.Context, name string, content []byte) error
	Delete(ctx context.Context, name string) error
}

// Vault is where the transcripts of one vault are kept: its text versions, the plugin's folder of its store and the format
// of the transcripts.
type Vault struct {
	Texts  host.TextVersions
	Folder Folder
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
	size  int64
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
		Path: j.path, Key: j.key, Source: "", SourceProperty: domain.TextSourceProperty{}, Kind: textKind, InputHash: j.hash, InputSize: j.size,
		KeptSegmentCount: 0, Segments: segments, IsPartial: false,
	})
	return err
}

func (j job) getAnswerName() string { return j.key + ".answer.json" }

func (j job) readAnswer(ctx context.Context) ([]transcript.Cue, bool, error) {
	raw, err := j.vault.Folder.Read(ctx, j.getAnswerName())
	if errors.Is(err, host.ErrNotExist) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, fmt.Errorf("read the answer for %s: %w", j.path, err)
	}
	cues, err := j.vault.Format.ParseAnswer(raw)
	if err != nil {
		return nil, false, j.deleteAnswer(ctx)
	}
	return cues, true, nil
}

func (j job) writeAnswer(ctx context.Context, cues []transcript.Cue) error {
	raw, err := j.vault.Format.EncodeAnswer(cues)
	if err != nil {
		return err
	}
	return j.vault.Folder.Write(ctx, j.getAnswerName(), raw)
}

func (j job) deleteAnswer(ctx context.Context) error {
	return j.vault.Folder.Delete(ctx, j.getAnswerName())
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
