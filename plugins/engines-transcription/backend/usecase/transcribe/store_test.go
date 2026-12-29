package transcribe

import (
	"context"
	"errors"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/engines-transcription/backend/domain/transcript"
	"github.com/jiva-studio/numen/plugins/engines-transcription/backend/internal/adapter/transcriptjson"
	"github.com/jiva-studio/numen/plugins/engines-transcription/backend/internal/testsupport"
)

const stateName = "k.state.json"

func newJob(state string) (*job, *testsupport.Space) {
	space := testsupport.NewSpace("Lectures")
	if state != "" {
		space.Folder.SetFile(stateName, state)
	}
	return &job{
		vault: "Lectures", path: lecture, key: "k", fileHash: "hash", fileSize: int64(len(lectureSound)),
		states: states{store: space.Folder, format: transcriptjson.Codec{}}, texts: space.Texts,
	}, space
}

func setPartial(space *testsupport.Space) {
	space.Texts.SetText(lecture, "k", heardBefore())
	space.Texts.SetVersions(lecture, "", domain.TextVersion{Path: lecture, PluginID: PluginID, Key: "k", IsPartial: true})
}

func TestABatchAddsItsCuesAndRecordsTheProgress(t *testing.T) {
	work, space := newJob(`{"ms":1000,"segments":1,"failure":"the model crashed"}`)
	setPartial(space)

	if err := work.putBatch(t.Context(), []transcript.Cue{{Text: "heard now", From: 1000, To: 1500}}, 1500); err != nil {
		t.Fatal(err)
	}

	if got, want := space.Texts.GetText(lecture, "k"), "heard before\nheard now\n"; got != want {
		t.Errorf("the partial transcript reads %q, want %q", got, want)
	}
	if got, want := space.Folder.GetFile(stateName), `{"ms":1500,"segments":2,"failure":"the model crashed"}`; got != want {
		t.Errorf("the state reads %s, want %s", got, want)
	}
}

func TestReadProgressStartsAgainWithoutAStateOrAPartialTranscript(t *testing.T) {
	for _, tc := range []struct {
		name       string
		hasPartial bool
		state      string
		wantMS     int
		wantState  string
	}{
		{name: "nothing"},
		{name: "a partial transcript without a state", hasPartial: true},
		{name: "a state that cannot be read", hasPartial: true, state: "{broken"},
		{name: "progress without its partial transcript", state: `{"ms":500,"segments":1}`},
		{
			name: "progress and a failure without the partial transcript", state: `{"ms":500,"segments":1,"failure":"the model crashed"}`,
			wantState: `{"failure":"the model crashed"}`,
		},
		{
			name: "a partial transcript and its state", hasPartial: true, state: heardState,
			wantMS: 1000, wantState: heardState,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			work, space := newJob(tc.state)
			if tc.hasPartial {
				setPartial(space)
			}

			ms, err := work.readProgress(t.Context())

			if ms != tc.wantMS || err != nil {
				t.Errorf("readProgress = (%d, %v), want (%d, nil)", ms, err, tc.wantMS)
			}
			if got := space.Folder.GetFile(stateName); got != tc.wantState {
				t.Errorf("the state reads %q, want %q", got, tc.wantState)
			}
		})
	}
}

func TestClearFailureKeepsTheProgressAlone(t *testing.T) {
	for _, tc := range []struct{ name, state, want string }{
		{"a failure after progress", `{"ms":500,"segments":10,"failure":"the model crashed"}`, `{"ms":500,"segments":10}`},
		{"a failure without progress", `{"failure":"the model crashed"}`, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			work, space := newJob(tc.state)

			if err := work.states.clearFailure(t.Context(), "k"); err != nil {
				t.Fatal(err)
			}

			if got := space.Folder.GetFile(stateName); got != tc.want {
				t.Errorf("the state reads %q, want %q", got, tc.want)
			}
		})
	}
}

func TestTheErrorsOfTheHostAreReturned(t *testing.T) {
	readProgress := func(ctx context.Context, work *job) error {
		ms, err := work.readProgress(ctx)
		if ms != 0 {
			return errors.New("progress was returned")
		}
		return err
	}
	putBatch := func(ctx context.Context, work *job) error {
		return work.putBatch(ctx, []transcript.Cue{{Text: "hi", From: 0, To: 100}}, 100)
	}
	putWhole := func(ctx context.Context, work *job) error { return work.putWhole(ctx) }
	errDisk := errors.New("disk error")
	failFolder := func(call string) func(*testsupport.Space) {
		return func(space *testsupport.Space) { space.Folder.SetError(call+" "+stateName, errDisk) }
	}
	failTexts := func(call string) func(*testsupport.Space) {
		return func(space *testsupport.Space) { space.Texts.SetError(call, errDisk) }
	}
	for name, tc := range map[string]struct {
		call  func(ctx context.Context, work *job) error
		fail  func(space *testsupport.Space)
		state string
	}{
		"readProgress, the state":             {readProgress, failFolder("Read"), heardState},
		"readProgress, the versions":          {readProgress, failTexts("ListVersions"), heardState},
		"readProgress of a broken state":      {readProgress, failFolder("Delete"), "{broken"},
		"putBatch, the read of the state":     {putBatch, failFolder("Read"), heardState},
		"putBatch, the version":               {putBatch, failTexts("PutVersion partial"), heardState},
		"putBatch, the write of the state":    {putBatch, failFolder("Write"), heardState},
		"putWhole, the read of the state":     {putWhole, failFolder("Read"), heardState},
		"putWhole, the version":               {putWhole, failTexts("PutVersion whole"), heardState},
		"putWhole, the deletion of the state": {putWhole, failFolder("Delete"), heardState},
		"hasFailed": {func(ctx context.Context, work *job) error {
			_, err := work.states.hasFailed(ctx, "k")
			return err
		}, failFolder("Read"), heardState},
		"writeFailure": {func(ctx context.Context, work *job) error { return work.states.writeFailure(ctx, "k", errBoom) }, failFolder("Read"), heardState},
		"clearFailure": {func(ctx context.Context, work *job) error { return work.states.clearFailure(ctx, "k") }, failFolder("Read"), heardState},
	} {
		t.Run(name, func(t *testing.T) {
			work, space := newJob(tc.state)
			setPartial(space)
			tc.fail(space)

			if err := tc.call(t.Context(), work); !errors.Is(err, errDisk) {
				t.Errorf("the call returned %v, want %v", err, errDisk)
			}
		})
	}
}
