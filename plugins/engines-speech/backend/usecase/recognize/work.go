package recognize

import (
	"context"
	"errors"
	"slices"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"

	"github.com/jiva-studio/numen/plugins/engines-speech/backend/domain/transcript"
	"github.com/jiva-studio/numen/plugins/engines-speech/backend/ports"
)

// pluginID is the identity the manifest gives the plugin.
const pluginID = "md.numen.engines.speech"

// errNotStored is a transcript the host did not store. The recording can be transcribed, so the failure is not kept.
var errNotStored = errors.New("store the transcript")

// work is a job at its recording: the hash and the size of the bytes, the state of the transcript, the turn in the queue and the
// length of the sound in milliseconds.
type work struct {
	job      ports.Job
	fileHash string
	fileSize int64
	texts    host.TextVersions
	state    stateFile
	tasks    Tasks
	turn     host.Turn
	length   int
}

func (w *work) settleFailure(ctx context.Context) (bool, error) {
	switch w.job.Origin {
	case ports.ByPerson:
		return false, w.state.clearFailure(ctx)
	case ports.Resumed:
		return false, nil
	case ports.Automatic:
	}
	return w.state.hasFailed(ctx)
}

func (w *work) hasTranscript(ctx context.Context) (bool, error) {
	if w.job.Origin == ports.ByPerson {
		return false, nil
	}
	listing, err := w.texts.ListVersions(ctx, w.job.Path)
	return err == nil && transcript.HasWhole(listing.Versions), err
}

func (w *work) keepFailure(ctx context.Context, err error) error {
	if errors.Is(err, context.Canceled) || errors.Is(err, errNotStored) {
		return err
	}
	return errors.Join(err, w.state.writeFailure(ctx, err))
}

func (w *work) storeBatch(ctx context.Context, cues []transcript.Cue, reached int) error {
	segments, err := w.state.getSegments(cues)
	if err != nil {
		return err
	}
	state, err := w.state.readState(ctx)
	if err != nil {
		return err
	}
	// A batch the state does not count yet is replaced by the next run.
	if err := w.putVersion(ctx, state.SegmentCount, segments, true); err != nil {
		return err
	}
	w.tasks.ShowProgress(ctx, w.job, reached, w.length)
	return w.state.writeState(ctx, transcript.State{MS: reached, SegmentCount: state.SegmentCount + len(segments), Failure: ""})
}

func (w *work) storeWhole(ctx context.Context) error {
	state, err := w.state.readState(ctx)
	if err != nil {
		return err
	}
	if err := w.putVersion(ctx, state.SegmentCount, nil, false); err != nil {
		return err
	}
	return w.state.deleteState(ctx)
}

func (w *work) hasVersion(ctx context.Context, isPartial bool) (bool, error) {
	listing, err := w.texts.ListVersions(ctx, w.job.Path)
	if err != nil {
		return false, err
	}
	return slices.ContainsFunc(listing.Versions, func(version domain.TextVersion) bool {
		return version.PluginID == pluginID && version.Key == w.state.key && version.IsPartial == isPartial
	}), nil
}

func (w *work) readProgress(ctx context.Context) (int, error) {
	state, err := w.state.readState(ctx)
	if err != nil || state.MS == 0 && state.SegmentCount == 0 {
		return 0, err
	}
	hasPartial, err := w.hasVersion(ctx, true)
	if err != nil {
		return 0, err
	}
	if !hasPartial {
		return 0, w.state.writeState(ctx, transcript.State{MS: 0, SegmentCount: 0, Failure: state.Failure})
	}
	return state.MS, nil
}

func (w *work) putVersion(ctx context.Context, keptCount int, segments []domain.TextSegment, isPartial bool) error {
	_, err := w.texts.PutVersion(ctx, host.TextPut{
		Path: w.job.Path, Key: w.state.key, Source: "", SourceProperty: domain.TextSourceProperty{}, Kind: transcript.TextKind, InputHash: w.fileHash, InputSize: w.fileSize,
		KeptSegmentCount: keptCount, Segments: segments, IsPartial: isPartial,
	})
	return err
}
