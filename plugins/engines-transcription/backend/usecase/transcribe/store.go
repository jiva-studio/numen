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

// transcripts are the transcripts kept in the plugin's folder of a vault's store, in the common
// format of text versions: `<key>.jsonl` whole, and `<key>.partial.jsonl` while a transcription is
// under way. `<key>.state.json` keeps how far the partial transcript got and how many of its bytes
// that is, after every batch of cues it claims, and the reason the last run failed. A whole
// transcript has no state file.
type transcripts struct {
	store  Folder
	format TextFormat
}

func getFileName(key string) string    { return key + ".jsonl" }
func getPartialName(key string) string { return key + ".partial.jsonl" }
func getStateName(key string) string   { return key + ".state.json" }

func isWholeFile(version domain.TextVersion) bool { return version.File == getFileName(version.Key) }

func (t transcripts) hasWhole(ctx context.Context, key string) (bool, error) {
	_, err := t.store.Read(ctx, getFileName(key))
	if errors.Is(err, host.ErrNotExist) {
		return false, nil
	}
	return err == nil, err
}

func (t transcripts) readState(ctx context.Context, key string) (transcript.State, error) {
	raw, err := t.store.Read(ctx, getStateName(key))
	if errors.Is(err, host.ErrNotExist) {
		return transcript.State{}, nil
	}
	if err != nil {
		return transcript.State{}, err
	}
	state, err := t.format.ParseState(raw)
	if err != nil {
		return transcript.State{}, errors.Join(t.store.Delete(ctx, getPartialName(key)), t.store.Delete(ctx, getStateName(key)))
	}
	return state, nil
}

func (t transcripts) writeState(ctx context.Context, key string, state transcript.State) error {
	if !state.HasProgress() && state.Failure == "" {
		return t.store.Delete(ctx, getStateName(key))
	}
	raw, err := t.format.EncodeState(state)
	// gomutants:disable-next-line BRANCH_IF reason="encoding two integers and a string cannot fail"
	if err != nil {
		return err
	}
	return t.store.Write(ctx, getStateName(key), raw)
}

func (t transcripts) readProgress(ctx context.Context, key string) (int, error) {
	state, err := t.readState(ctx, key)
	if err != nil {
		return 0, err
	}
	if !state.HasProgress() {
		return 0, t.store.Delete(ctx, getPartialName(key))
	}
	partial, err := t.store.Read(ctx, getPartialName(key))
	if errors.Is(err, host.ErrNotExist) {
		return 0, t.writeState(ctx, key, transcript.State{MS: 0, Size: 0, Failure: state.Failure})
	}
	if err != nil {
		return 0, err
	}
	if state.Size < 0 || int64(len(partial)) < state.Size {
		if err := t.store.Delete(ctx, getPartialName(key)); err != nil {
			return 0, err
		}
		return 0, t.writeState(ctx, key, transcript.State{MS: 0, Size: 0, Failure: state.Failure})
	}
	// gomutants:disable-next-line CONDITIONALS_BOUNDARY reason="writing partial[:state.Size] when len(partial) equals state.Size writes identical bytes"
	if int64(len(partial)) > state.Size {
		if err := t.store.Write(ctx, getPartialName(key), partial[:state.Size]); err != nil {
			return 0, err
		}
	}
	return state.MS, nil
}

func (t transcripts) appendBatch(ctx context.Context, key string, cues []transcript.Cue, ms int) error {
	segments, err := getSegments(t.format, cues)
	// gomutants:disable-next-line BRANCH_IF reason="getSegments on finite integer timestamps cannot fail"
	if err != nil {
		return err
	}
	state, err := t.readState(ctx, key)
	if err != nil {
		return err
	}
	if err := host.AppendText(ctx, t.store, getPartialName(key), segments); err != nil {
		return err
	}
	partial, err := t.store.Read(ctx, getPartialName(key))
	if err != nil {
		return err
	}
	return t.writeState(ctx, key, transcript.State{MS: ms, Size: int64(len(partial)), Failure: state.Failure})
}

func (t transcripts) writeWhole(ctx context.Context, key string) error {
	// The recorded version names the partial file, so that file stays until the whole one is recorded.
	partial, err := t.store.Read(ctx, getPartialName(key))
	if err != nil {
		return err
	}
	return t.store.Write(ctx, getFileName(key), partial)
}

func (t transcripts) deletePartial(ctx context.Context, key string) error {
	return errors.Join(t.store.Delete(ctx, getPartialName(key)), t.store.Delete(ctx, getStateName(key)))
}

func (t transcripts) hasFailed(ctx context.Context, key string) (bool, error) {
	state, err := t.readState(ctx, key)
	return state.Failure != "", err
}

func (t transcripts) writeFailure(ctx context.Context, key string, reason error) error {
	state, err := t.readState(ctx, key)
	if err != nil {
		return err
	}
	state.Failure = reason.Error()
	return t.writeState(ctx, key, state)
}

func (t transcripts) clearFailure(ctx context.Context, key string) error {
	state, err := t.readState(ctx, key)
	if err != nil || state.Failure == "" {
		return err
	}
	state.Failure = ""
	return t.writeState(ctx, key, state)
}
