package transcribe

import (
	"context"
	"errors"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/engines-transcription/backend/domain/transcript"
)

// textKind labels the text versions the plugin creates.
const textKind domain.TextKind = "transcript"

func getTranscriptionKey(fileHash string) string { return fileHash }

// states are the states of the transcriptions of a vault that have not ended, `<key>.state.json` in the plugin's folder
// of its store: how far the partial transcript got and how many of its segments that is, after every batch of cues the
// host has, and the reason the last run failed. A whole transcript has no state file.
type states struct {
	store  Folder
	format TextFormat
}

func getStateName(key string) string { return key + ".state.json" }

func (t states) readState(ctx context.Context, key string) (transcript.State, error) {
	raw, err := t.store.Read(ctx, getStateName(key))
	if errors.Is(err, host.ErrNotExist) {
		return transcript.State{}, nil
	}
	if err != nil {
		return transcript.State{}, err
	}
	state, err := t.format.ParseState(raw)
	if err != nil {
		return transcript.State{}, t.deleteState(ctx, key)
	}
	return state, nil
}

func (t states) writeState(ctx context.Context, key string, state transcript.State) error {
	if !state.HasProgress() && state.Failure == "" {
		return t.deleteState(ctx, key)
	}
	raw, err := t.format.EncodeState(state)
	// gomutants:disable-next-line BRANCH_IF reason="encoding two integers and a string cannot fail"
	if err != nil {
		return err
	}
	return t.store.Write(ctx, getStateName(key), raw)
}

func (t states) deleteState(ctx context.Context, key string) error {
	return t.store.Delete(ctx, getStateName(key))
}

func (t states) hasFailed(ctx context.Context, key string) (bool, error) {
	state, err := t.readState(ctx, key)
	return state.Failure != "", err
}

func (t states) writeFailure(ctx context.Context, key string, reason error) error {
	state, err := t.readState(ctx, key)
	if err != nil {
		return err
	}
	state.Failure = reason.Error()
	return t.writeState(ctx, key, state)
}

func (t states) clearFailure(ctx context.Context, key string) error {
	state, err := t.readState(ctx, key)
	if err != nil || state.Failure == "" {
		return err
	}
	state.Failure = ""
	return t.writeState(ctx, key, state)
}

func (j *job) hasVersion(ctx context.Context, isPartial bool) (bool, error) {
	listing, err := j.texts.ListVersions(ctx, j.path)
	if err != nil {
		return false, err
	}
	for _, version := range listing.Versions {
		if version.Key == j.key && version.PluginID == PluginID && version.IsPartial == isPartial {
			return true, nil
		}
	}
	return false, nil
}

func (j *job) readProgress(ctx context.Context) (int, error) {
	state, err := j.states.readState(ctx, j.key)
	if err != nil || !state.HasProgress() {
		return 0, err
	}
	hasPartial, err := j.hasVersion(ctx, true)
	if err != nil {
		return 0, err
	}
	if !hasPartial {
		return 0, j.states.writeState(ctx, j.key, transcript.State{MS: 0, SegmentCount: 0, Failure: state.Failure})
	}
	return state.MS, nil
}

func (j *job) putBatch(ctx context.Context, cues []transcript.Cue, ms int) error {
	segments, err := getSegments(j.states.format, cues)
	// gomutants:disable-next-line BRANCH_IF reason="getSegments on finite integer timestamps cannot fail"
	if err != nil {
		return err
	}
	state, err := j.states.readState(ctx, j.key)
	if err != nil {
		return err
	}
	// A batch the state does not count yet is replaced by the next run.
	if err := j.putVersion(ctx, state.SegmentCount, segments, true); err != nil {
		return err
	}
	return j.states.writeState(ctx, j.key, transcript.State{
		MS: ms, SegmentCount: state.SegmentCount + len(segments), Failure: state.Failure,
	})
}

func (j *job) putWhole(ctx context.Context) error {
	state, err := j.states.readState(ctx, j.key)
	if err != nil || !state.HasProgress() {
		return err
	}
	if err := j.putVersion(ctx, state.SegmentCount, nil, false); err != nil {
		return err
	}
	return j.states.deleteState(ctx, j.key)
}

func (j *job) putVersion(ctx context.Context, keptCount int, segments []domain.TextSegment, isPartial bool) error {
	_, err := j.texts.PutVersion(ctx, host.TextPut{
		Path: j.path, Key: j.key, Source: "", Kind: textKind, InputHash: j.fileHash, InputSize: j.fileSize,
		KeptSegmentCount: keptCount, Segments: segments, IsPartial: isPartial,
	})
	return err
}
