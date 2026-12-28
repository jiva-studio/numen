package transcribe

import (
	"context"
	"errors"
	"strings"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"

	"github.com/jiva-studio/numen/plugins/engines-speech/backend/domain/transcript"
)

// pluginID is the identity the manifest gives the plugin.
const pluginID = "md.numen.engines.speech"

// textKind labels the text versions that are transcripts, whichever plugin made them.
const textKind domain.TextKind = "transcript"

// partialExtension ends the file of a transcript whose run has not ended, in the common format of text versions.
const partialExtension = ".partial.jsonl"

// findTranscript returns the version that is read where a whole transcript of any plugin is among the versions of the
// recording.
func findTranscript(ctx context.Context, texts host.TextVersions, path string) (domain.TextVersionID, bool, error) {
	listing, err := texts.ListVersions(ctx, path)
	if err != nil {
		return "", false, err
	}
	for _, version := range listing.Versions {
		if version.Kind == textKind && !strings.HasSuffix(version.File, partialExtension) {
			return listing.Live, true, nil
		}
	}
	return "", false, nil
}

// transcripts is one transcript in the plugin's folder of a vault's store: `<key>.jsonl` whole, and
// `<key>.partial.jsonl` while its run has not ended. `<key>.state.json` keeps how far the partial transcript got and
// how many of its bytes that is, and why the last run failed. A whole transcript has no state file.
type transcripts struct {
	folder Folder
	format Format
	key    string
}

func (t transcripts) getFileName() string    { return t.key + ".jsonl" }
func (t transcripts) getPartialName() string { return t.key + partialExtension }
func (t transcripts) getStateName() string   { return t.key + ".state.json" }

func (t transcripts) hasWhole(ctx context.Context) (bool, error) {
	_, err := t.folder.Read(ctx, t.getFileName())
	if errors.Is(err, host.ErrNotExist) {
		return false, nil
	}
	return err == nil, err
}

func (t transcripts) readState(ctx context.Context) (transcript.State, error) {
	raw, err := t.folder.Read(ctx, t.getStateName())
	if errors.Is(err, host.ErrNotExist) {
		return transcript.State{}, nil
	}
	if err != nil {
		return transcript.State{}, err
	}
	state, err := t.format.ParseState(raw)
	if err != nil {
		return transcript.State{}, t.deletePartial(ctx)
	}
	return state, nil
}

func (t transcripts) writeState(ctx context.Context, state transcript.State) error {
	if state == (transcript.State{}) {
		return t.folder.Delete(ctx, t.getStateName())
	}
	raw, err := t.format.EncodeState(state)
	if err != nil {
		return err
	}
	return t.folder.Write(ctx, t.getStateName(), raw)
}

func (t transcripts) updateState(ctx context.Context, change func(*transcript.State)) error {
	state, err := t.readState(ctx)
	if err != nil {
		return err
	}
	changed := state
	change(&changed)
	if changed == state {
		return nil
	}
	return t.writeState(ctx, changed)
}

// readProgress returns the millisecond the partial transcript reaches, and cuts it to the bytes the state counts.
func (t transcripts) readProgress(ctx context.Context) (int, error) {
	state, err := t.readState(ctx)
	if err != nil {
		return 0, err
	}
	partial, err := t.folder.Read(ctx, t.getPartialName())
	if err != nil && !errors.Is(err, host.ErrNotExist) {
		return 0, err
	}
	if err != nil || int64(len(partial)) < state.Size {
		state.MS, state.Size = 0, 0
	}
	return state.MS, t.folder.Write(ctx, t.getPartialName(), partial[:state.Size])
}

func (t transcripts) appendBatch(ctx context.Context, cues []transcript.Cue, ms int) error {
	segments, err := t.getSegments(cues)
	if err != nil {
		return err
	}
	if err := host.AppendText(ctx, t.folder, t.getPartialName(), segments); err != nil {
		return err
	}
	partial, err := t.folder.Read(ctx, t.getPartialName())
	if err != nil {
		return err
	}
	return t.writeState(ctx, transcript.State{MS: ms, Size: int64(len(partial)), Failure: ""})
}

func (t transcripts) writeWhole(ctx context.Context) error {
	// The recorded version names the partial file, so that file stays until the whole one is recorded.
	partial, err := t.folder.Read(ctx, t.getPartialName())
	if err != nil {
		return err
	}
	return t.folder.Write(ctx, t.getFileName(), partial)
}

func (t transcripts) deletePartial(ctx context.Context) error {
	return errors.Join(t.folder.Delete(ctx, t.getPartialName()), t.folder.Delete(ctx, t.getStateName()))
}

func (t transcripts) hasFailed(ctx context.Context) (bool, error) {
	state, err := t.readState(ctx)
	return state.Failure != "", err
}

func (t transcripts) writeFailure(ctx context.Context, reason error) error {
	return t.updateState(ctx, func(state *transcript.State) { state.Failure = reason.Error() })
}

func (t transcripts) clearFailure(ctx context.Context) error {
	return t.updateState(ctx, func(state *transcript.State) { state.Failure = "" })
}

func (t transcripts) getSegments(cues []transcript.Cue) ([]domain.TextSegment, error) {
	segments := make([]domain.TextSegment, 0, len(cues))
	for _, cue := range cues {
		text := strings.TrimSpace(cue.Text)
		if text == "" {
			continue
		}
		selector, err := t.format.EncodeSelector(cue.From, cue.To)
		if err != nil {
			return nil, err
		}
		segments = append(segments, domain.TextSegment{Text: text + "\n", Heading: "", Selector: selector})
	}
	return segments, nil
}
