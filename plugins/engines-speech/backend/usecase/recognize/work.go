package recognize

import (
	"context"
	"errors"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"

	"github.com/jiva-studio/numen/plugins/engines-speech/backend/domain/transcript"
	"github.com/jiva-studio/numen/plugins/engines-speech/backend/ports"
)

// pluginID is the identity the manifest gives the plugin.
const pluginID = "md.numen.engines.speech"

// work is a job at its recording: the hash of the bytes, the transcript they are kept in, the turn in the queue and the
// length of the sound in milliseconds.
type work struct {
	job      ports.Job
	fileHash string
	texts    host.TextVersions
	store    transcripts
	tasks    Tasks
	turn     host.Turn
	length   int
}

// settleFailure reports whether the run is skipped because an earlier one failed on the same bytes. A person who asks
// again starts the recording anew.
func (w *work) settleFailure(ctx context.Context) (bool, error) {
	switch w.job.Origin {
	case ports.ByPerson:
		return false, w.store.clearFailure(ctx)
	case ports.Resumed:
		return false, nil
	case ports.Automatic:
	}
	return w.store.hasFailed(ctx)
}

// hasTranscript reports whether the recording has a whole transcript of any plugin. A run a person just asked for is
// made anyway.
func (w *work) hasTranscript(ctx context.Context) (bool, error) {
	if w.job.Origin == ports.ByPerson {
		return false, nil
	}
	listing, err := w.texts.ListVersions(ctx, w.job.Path)
	return err == nil && transcript.HasWhole(listing.Versions), err
}

func (w *work) keepFailure(ctx context.Context, err error) error {
	if errors.Is(err, context.Canceled) {
		return err
	}
	return errors.Join(err, w.store.writeFailure(ctx, err))
}

func (w *work) storeBatch(ctx context.Context, cues []transcript.Cue, reached int) error {
	if err := w.store.appendBatch(ctx, cues, reached); err != nil {
		return err
	}
	w.tasks.ShowProgress(ctx, w.job, reached, w.length)
	return w.putVersion(ctx, getPartialName(w.store.key))
}

func (w *work) recordWhole(ctx context.Context) error {
	listing, err := w.texts.ListVersions(ctx, w.job.Path)
	if err != nil {
		return err
	}
	file := getFileName(w.store.key)
	isRecorded := false
	for _, version := range listing.Versions {
		isRecorded = isRecorded || version.PluginID == pluginID && version.File == file
	}
	if !isRecorded {
		if err := w.putVersion(ctx, file); err != nil {
			return err
		}
	}
	return w.store.deletePartial(ctx)
}

func (w *work) putVersion(ctx context.Context, file string) error {
	_, err := w.texts.PutVersion(ctx, host.TextPut{
		Path: w.job.Path, Key: w.store.key, Source: "", SourceProperty: domain.TextSourceProperty{}, Kind: transcript.TextKind, InputHash: w.fileHash, File: file,
	})
	return err
}
