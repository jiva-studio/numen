package transcribe

import (
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"

	"github.com/jiva-studio/numen/plugins/engines-speech/backend/domain/speech"
	"github.com/jiva-studio/numen/plugins/engines-speech/backend/domain/transcript"
	"github.com/jiva-studio/numen/plugins/engines-speech/backend/ports"
)

// batchSize is how many pieces are recognized before the transcript is stored and published.
const batchSize = 4

var (
	errNoModel = errors.New("the speech model could not be downloaded")
	errChanged = errors.New("the recording changed while it waited for its turn")
)

// job is a run at its recording: the hash of the bytes, the transcript they are kept in and the turn in the queue.
type job struct {
	run
	fileHash string
	texts    host.TextVersions
	store    transcripts
	turn     host.Turn
}

func (t *Transcriber) transcribe(ctx context.Context, r run) error {
	fileHash, err := t.readHash(ctx, r)
	if err != nil {
		return err
	}
	vault := t.deps.GetVault(r.vault)
	j := &job{
		run: r, fileHash: fileHash, texts: vault.Texts, turn: nil,
		store: transcripts{folder: vault.Folder, format: t.deps.Format, key: fileHash + "-" + r.spoken.Tag},
	}
	unlock, err := t.runs.lockContent(ctx, r.vault, j.store.key, func() { t.reportTask(ctx, r.newTask(taskTranscribing)) })
	if err != nil {
		return err
	}
	defer unlock()
	isWhole, err := j.store.hasWhole(ctx)
	if err != nil {
		return err
	}
	if isWhole {
		return j.recordWhole(ctx)
	}
	if isSkipped, err := j.settleFailure(ctx); err != nil || isSkipped {
		return err
	}
	return t.transcribeInTurn(ctx, j)
}

// readHash returns the hash of the recording and keeps none of its bytes: the run may wait for hours.
func (t *Transcriber) readHash(ctx context.Context, r run) (string, error) {
	raw, err := t.deps.Files.ReadFile(ctx, r.vault, r.path)
	if err != nil {
		return "", fmt.Errorf("read %s: %w", r.path, err)
	}
	return domain.HashContent(raw), nil
}

func (t *Transcriber) transcribeInTurn(ctx context.Context, j *job) (err error) {
	// The download holds no turn, so other work runs meanwhile.
	t.reportTask(ctx, j.newTask(taskWaiting))
	if err := t.deps.Models.Wait(ctx, j.spoken); err != nil {
		return errors.Join(errNoModel, err)
	}
	if err := t.takeTurn(ctx, j); err != nil {
		return err
	}
	defer func() { err = errors.Join(err, j.turn.Release()) }()
	if j.origin == automatic {
		// Another plugin may have transcribed the recording while this run waited.
		if _, isDone, err := findTranscript(ctx, j.texts, j.path); err != nil || isDone {
			return err
		}
	}
	raw, err := t.deps.Files.ReadFile(ctx, j.vault, j.path)
	if err != nil {
		return fmt.Errorf("read %s: %w", j.path, err)
	}
	if domain.HashContent(raw) != j.fileHash {
		return fmt.Errorf("%s: %w", j.path, errChanged)
	}
	model, endUse, err := t.deps.Models.Use(ctx, j.spoken)
	if err != nil {
		return fmt.Errorf("open the speech model: %w", err)
	}
	defer endUse()
	if err := t.recognize(ctx, j, model, raw); err != nil {
		return j.keepFailure(ctx, err)
	}
	if err := j.store.writeWhole(ctx); err != nil {
		return err
	}
	return j.recordWhole(ctx)
}

func (t *Transcriber) recognize(ctx context.Context, j *job, model ports.Recognizer, raw []byte) (err error) {
	from, err := j.store.readProgress(ctx)
	if err != nil {
		return err
	}
	recording, err := t.deps.OpenRecording(raw)
	if err != nil {
		return fmt.Errorf("%s cannot be opened: %w", j.path, err)
	}
	file, err := model.OpenFile(j.spoken.Code)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, file.Close()) }()
	hearing := &hearing{t: t, job: j, file: file, start: from, length: recording.GetDuration(), cues: nil, reached: from, count: 0}
	hearing.reportProgress(ctx)
	if err := hearing.hear(ctx, recording); err != nil {
		return err
	}
	if err := file.Finish(); err != nil {
		return hearing.locate(err)
	}
	if err := hearing.readPieces(ctx); err != nil {
		return err
	}
	return hearing.store(ctx)
}

// hearing is the recognition of one recording: the pieces recognized since the transcript was stored last, and the
// millisecond they reach. The recognizer counts its time from start.
type hearing struct {
	t       *Transcriber
	job     *job
	file    ports.File
	start   int
	length  int
	cues    []transcript.Cue
	reached int
	count   int
}

// hear recognizes the recording from the millisecond start to its end.
func (h *hearing) hear(ctx context.Context, recording Recording) error {
	unread := h.start * (speech.SampleRate / 1000)
	for {
		sound, err := recording.Read()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("decode %s: %w", h.job.path, err)
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		skipped := min(unread, len(sound))
		unread -= skipped
		if err := h.file.Push(sound[skipped:]); err != nil {
			return h.locate(err)
		}
		if err := h.readPieces(ctx); err != nil {
			return err
		}
	}
}

func (h *hearing) readPieces(ctx context.Context) error {
	for {
		if err := h.t.deps.Priority.WaitForDictations(ctx); err != nil {
			return err
		}
		piece, isRead, err := h.file.ReadPiece()
		if err != nil {
			return h.locate(err)
		}
		if !isRead {
			return nil
		}
		h.cues = append(h.cues, transcript.Cue{Text: piece.Text, From: h.start + piece.From, To: h.start + piece.To})
		h.reached = h.start + piece.End
		h.count++
		if h.count < batchSize {
			continue
		}
		if err := h.store(ctx); err != nil {
			return err
		}
		if err := h.t.yieldTurn(ctx, h.job); err != nil {
			return err
		}
	}
}

func (h *hearing) store(ctx context.Context) error {
	if h.count == 0 {
		return nil
	}
	if err := h.job.store.appendBatch(ctx, h.cues, h.reached); err != nil {
		return err
	}
	h.cues, h.count = nil, 0
	h.reportProgress(ctx)
	return h.job.putVersion(ctx, h.job.store.getPartialName())
}

func (h *hearing) locate(err error) error {
	return fmt.Errorf("transcribe %s at %s: %w", h.job.path, transcript.FormatTimestamp(h.reached), err)
}

func (h *hearing) reportProgress(ctx context.Context) {
	task := h.job.newTask(taskTranscribing)
	task.CompletedCount, task.TotalCount, task.Unit = int64(h.reached/1000), int64(h.length/1000), host.UnitSeconds
	h.t.reportTask(ctx, task)
}

func (t *Transcriber) takeTurn(ctx context.Context, j *job) error {
	turn, err := t.deps.Queue.EnqueueWork(ctx, host.Work{
		IsUserStarted: j.origin != automatic, NotifyWaiting: func() { t.reportTask(ctx, j.newTask(taskTranscribing)) },
	})
	if err != nil {
		return err
	}
	j.turn = turn
	return nil
}

func (t *Transcriber) yieldTurn(ctx context.Context, j *job) error {
	select {
	case <-j.turn.WatchWaiting():
	default:
		return nil
	}
	if err := j.turn.Release(); err != nil {
		return err
	}
	return t.takeTurn(ctx, j)
}

// settleFailure reports whether the run is skipped because an earlier one failed on the same bytes. A person who asks
// again starts the recording anew.
func (j *job) settleFailure(ctx context.Context) (bool, error) {
	if j.origin == byPerson {
		return false, j.store.clearFailure(ctx)
	}
	if j.origin == resumed {
		return false, nil
	}
	return j.store.hasFailed(ctx)
}

func (j *job) keepFailure(ctx context.Context, err error) error {
	if errors.Is(err, context.Canceled) {
		return err
	}
	return errors.Join(err, j.store.writeFailure(ctx, err))
}

func (j *job) recordWhole(ctx context.Context) error {
	listing, err := j.texts.ListVersions(ctx, j.path)
	if err != nil {
		return err
	}
	isRecorded := false
	for _, version := range listing.Versions {
		isRecorded = isRecorded || version.PluginID == pluginID && version.File == j.store.getFileName()
	}
	if !isRecorded {
		if err := j.putVersion(ctx, j.store.getFileName()); err != nil {
			return err
		}
	}
	return j.store.deletePartial(ctx)
}

func (j *job) putVersion(ctx context.Context, file string) error {
	_, err := j.texts.PutVersion(ctx, host.TextPut{
		Path: j.path, Key: j.store.key, Source: "", SourceProperty: domain.TextSourceProperty{}, Kind: textKind, InputHash: j.fileHash, File: file,
	})
	return err
}
