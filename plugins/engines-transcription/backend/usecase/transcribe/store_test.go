package transcribe

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/jiva-studio/numen/plugins/engines-transcription/backend/domain/transcript"
	"github.com/jiva-studio/numen/plugins/engines-transcription/backend/internal/adapter/transcriptjson"
	"github.com/jiva-studio/numen/plugins/engines-transcription/backend/internal/testsupport"
)

const heardLine = `{"text":"heard before\n","selector":{"t":[0,1]}}` + "\n"

func newTranscripts() (transcripts, *testsupport.Folder) {
	folder := testsupport.NewSpace("Lectures").Folder
	return transcripts{store: folder, format: transcriptjson.Codec{}}, folder
}

func TestAppendBatchAddsTheCuesAndRecordsTheProgress(t *testing.T) {
	store, folder := newTranscripts()
	folder.SetFile("k.state.json", `{"failure":"the model crashed"}`)

	if err := store.appendBatch(t.Context(), "k", []transcript.Cue{{Text: "heard before", From: 0, To: 1000}}, 1500); err != nil {
		t.Fatal(err)
	}

	if got := folder.GetFile("k.partial.jsonl"); got != heardLine {
		t.Errorf("the partial transcript holds %q, want %q", got, heardLine)
	}
	if got, want := folder.GetFile("k.state.json"), `{"ms":1500,"size":49,"failure":"the model crashed"}`; got != want {
		t.Errorf("the state reads %s, want %s", got, want)
	}
}

func TestReadProgressRepairsTheFilesOfAnInterruptedRun(t *testing.T) {
	for _, tc := range []struct {
		name        string
		partial     string
		state       string
		wantMS      int
		wantPartial string
		wantState   string
	}{
		{name: "nothing"},
		{name: "a partial transcript without a state", partial: heardLine},
		{name: "a state that cannot be read", partial: heardLine, state: "{broken"},
		{name: "progress without its partial transcript", state: `{"ms":500,"size":10}`},
		{
			name: "progress and a failure without the partial transcript", state: `{"ms":500,"size":10,"failure":"the model crashed"}`,
			wantState: `{"failure":"the model crashed"}`,
		},
		{name: "a state of negative size", partial: heardLine, state: `{"ms":500,"size":-5}`},
		{name: "a partial transcript shorter than its state", partial: heardLine, state: `{"ms":500,"size":200}`},
		{
			name: "a partial transcript longer than its state", partial: heardLine + `{"text":"a batch that did not la`, state: `{"ms":1000,"size":49}`,
			wantMS: 1000, wantPartial: heardLine, wantState: `{"ms":1000,"size":49}`,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			store, folder := newTranscripts()
			if tc.partial != "" {
				folder.SetFile("k.partial.jsonl", tc.partial)
			}
			if tc.state != "" {
				folder.SetFile("k.state.json", tc.state)
			}

			ms, err := store.readProgress(t.Context(), "k")

			if ms != tc.wantMS || err != nil {
				t.Errorf("readProgress = (%d, %v), want (%d, nil)", ms, err, tc.wantMS)
			}
			if got := folder.GetFile("k.partial.jsonl"); got != tc.wantPartial {
				t.Errorf("the partial transcript holds %q, want %q", got, tc.wantPartial)
			}
			if got := folder.GetFile("k.state.json"); got != tc.wantState {
				t.Errorf("the state reads %q, want %q", got, tc.wantState)
			}
		})
	}
}

func TestClearFailureKeepsTheProgressAlone(t *testing.T) {
	for _, tc := range []struct{ name, state, want string }{
		{"a failure after progress", `{"ms":500,"size":10,"failure":"the model crashed"}`, `{"ms":500,"size":10}`},
		{"a failure without progress", `{"failure":"the model crashed"}`, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			store, folder := newTranscripts()
			folder.SetFile("k.state.json", tc.state)

			if err := store.clearFailure(t.Context(), "k"); err != nil {
				t.Fatal(err)
			}

			if got := folder.GetFile("k.state.json"); got != tc.want {
				t.Errorf("the state reads %q, want %q", got, tc.want)
			}
		})
	}
}

func TestDeletePartialKeepsTheWholeTranscript(t *testing.T) {
	store, folder := newTranscripts()
	folder.SetFile("k.jsonl", heardLine)
	folder.SetFile("k.partial.jsonl", heardLine)
	folder.SetFile("k.state.json", `{"ms":1000,"size":49}`)

	if err := store.deletePartial(t.Context(), "k"); err != nil {
		t.Fatal(err)
	}

	if names := folder.ListNames(); !slices.Equal(names, []string{"k.jsonl"}) {
		t.Errorf("the folder holds %v, want the whole transcript alone", names)
	}
}

func TestTheErrorsOfTheFolderAreReturned(t *testing.T) {
	const progress = `{"ms":500,"size":2}`
	hasWhole := func(ctx context.Context, store transcripts) error {
		isWhole, err := store.hasWhole(ctx, "k")
		if isWhole {
			return errors.New("a whole transcript was found")
		}
		return err
	}
	readProgress := func(ctx context.Context, store transcripts) error {
		ms, err := store.readProgress(ctx, "k")
		if ms != 0 {
			return errors.New("progress was returned")
		}
		return err
	}
	appendBatch := func(ctx context.Context, store transcripts) error {
		return store.appendBatch(ctx, "k", []transcript.Cue{{Text: "hi", From: 0, To: 100}}, 100)
	}
	writeWhole := func(ctx context.Context, store transcripts) error { return store.writeWhole(ctx, "k") }
	deletePartial := func(ctx context.Context, store transcripts) error { return store.deletePartial(ctx, "k") }
	for _, tc := range []struct {
		name  string
		call  func(ctx context.Context, store transcripts) error
		fails string
		state string
	}{
		{"hasWhole", hasWhole, "Read k.jsonl", progress},
		{"readProgress", readProgress, "Read k.state.json", progress},
		{"readProgress", readProgress, "Read k.partial.jsonl", progress},
		{"readProgress", readProgress, "Write k.partial.jsonl", progress},
		{"readProgress of a broken state", readProgress, "Delete k.partial.jsonl", "{broken"},
		{"readProgress of a broken state", readProgress, "Delete k.state.json", "{broken"},
		{"readProgress of a short partial transcript", readProgress, "Delete k.partial.jsonl", `{"ms":500,"size":200}`},
		{"appendBatch", appendBatch, "Read k.state.json", progress},
		{"appendBatch", appendBatch, "Append k.partial.jsonl", progress},
		{"appendBatch", appendBatch, "Read k.partial.jsonl", progress},
		{"appendBatch", appendBatch, "Write k.state.json", progress},
		{"writeWhole", writeWhole, "Read k.partial.jsonl", progress},
		{"writeWhole", writeWhole, "Write k.jsonl", progress},
		{"deletePartial", deletePartial, "Delete k.partial.jsonl", progress},
		{"deletePartial", deletePartial, "Delete k.state.json", progress},
		{"hasFailed", func(ctx context.Context, store transcripts) error {
			_, err := store.hasFailed(ctx, "k")
			return err
		}, "Read k.state.json", progress},
		{"writeFailure", func(ctx context.Context, store transcripts) error { return store.writeFailure(ctx, "k", errBoom) }, "Read k.state.json", progress},
		{"clearFailure", func(ctx context.Context, store transcripts) error { return store.clearFailure(ctx, "k") }, "Read k.state.json", progress},
	} {
		t.Run(tc.name+" "+tc.fails, func(t *testing.T) {
			store, folder := newTranscripts()
			folder.SetFile("k.partial.jsonl", "12345")
			folder.SetFile("k.state.json", tc.state)
			errDisk := errors.New("disk error")
			folder.SetError(tc.fails, errDisk)

			if err := tc.call(t.Context(), store); !errors.Is(err, errDisk) {
				t.Errorf("the call returned %v, want %v", err, errDisk)
			}
		})
	}
}
