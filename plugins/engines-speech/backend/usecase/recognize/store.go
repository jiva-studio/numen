package recognize

import (
	"context"
	"errors"
	"strings"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"

	"github.com/jiva-studio/numen/plugins/engines-speech/backend/domain/transcript"
	"github.com/jiva-studio/numen/plugins/engines-speech/backend/ports"
)

// stateFile is `<key>.state.json` in the plugin's folder of a vault's store. It keeps how far the partial transcript of
// a run that has not ended got and how many of its segments that is, and why the last run failed. A whole transcript has
// no state file.
type stateFile struct {
	folder ports.Folder
	format Format
	key    string
}

func getStateName(key string) string { return key + ".state.json" }

func (t stateFile) readState(ctx context.Context) (transcript.State, error) {
	raw, err := t.folder.Read(ctx, getStateName(t.key))
	if errors.Is(err, host.ErrNotExist) {
		return transcript.State{}, nil
	}
	if err != nil {
		return transcript.State{}, err
	}
	state, err := t.format.ParseState(raw)
	if err != nil {
		return transcript.State{}, t.deleteState(ctx)
	}
	return state, nil
}

func (t stateFile) writeState(ctx context.Context, state transcript.State) error {
	if state.IsEmpty() {
		return t.deleteState(ctx)
	}
	raw, err := t.format.EncodeState(state)
	if err != nil {
		return err
	}
	return t.folder.Write(ctx, getStateName(t.key), raw)
}

func (t stateFile) deleteState(ctx context.Context) error {
	return t.folder.Delete(ctx, getStateName(t.key))
}

func (t stateFile) updateState(ctx context.Context, change func(*transcript.State)) error {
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

func (t stateFile) hasFailed(ctx context.Context) (bool, error) {
	state, err := t.readState(ctx)
	return state.Failure != "", err
}

func (t stateFile) writeFailure(ctx context.Context, reason error) error {
	return t.updateState(ctx, func(state *transcript.State) { state.Failure = reason.Error() })
}

func (t stateFile) clearFailure(ctx context.Context) error {
	return t.updateState(ctx, func(state *transcript.State) { state.Failure = "" })
}

func (t stateFile) getSegments(cues []transcript.Cue) ([]domain.TextSegment, error) {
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
