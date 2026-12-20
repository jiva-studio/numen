package transcribe

import (
	"context"
	"errors"
	"strings"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/connections-compute/backend/domain/transcript"
)

// fileExtension ends the name of a transcript in the plugin's folder: `<hash of the recording>.jsonl`.
const fileExtension = ".jsonl"

// job is one recording being transcribed: its path, the hash of its bytes the transcript is kept under, the
// plugin's folder of its vault and the text versions of its vault.
type job struct {
	path   string
	key    string
	folder Folder
	texts  host.TextVersions
}

func (j job) getFileName() string { return j.key + fileExtension }

func (j job) hasTranscript(ctx context.Context) (bool, error) {
	_, err := j.folder.Read(ctx, j.getFileName())
	if errors.Is(err, host.ErrNotExist) {
		return false, nil
	}
	return err == nil, err
}

// putKeptVersion records the kept transcript of the bytes for the path, where it is kept, and reports whether it is.
func (j job) putKeptVersion(ctx context.Context) (bool, error) {
	isKept, err := j.hasTranscript(ctx)
	if err != nil || !isKept {
		return false, err
	}
	return true, j.putVersionOnce(ctx)
}

func (j job) putVersionOnce(ctx context.Context) error {
	listing, err := j.texts.ListVersions(ctx, j.path)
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
	_, err := j.texts.PutVersion(ctx, host.TextPut{
		Path: j.path, Key: j.key, Source: "", SourceProperty: domain.TextSourceProperty{}, Kind: textKind, InputHash: j.key, File: j.getFileName(),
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
