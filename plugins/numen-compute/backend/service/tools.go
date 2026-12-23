package service

import (
	"context"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/tools"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/api"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/domain/recording"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/usecase/agentoffer"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/usecase/hostsettings"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/usecase/transcribe"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/usecase/websearch"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/wire/webwire"
)

// The instruction sentences of transcript_create: when to call it and what it returns.
const (
	transcriptSlowSentence       = "Transcription takes a while: the recording is sent to the Numen Compute server and heard there."
	transcriptBackgroundSentence = "transcript_create returns a task id at once and the transcription runs in the background; the transcript can be read and searched once it is written."
	transcriptOnceSentence       = "Call transcript_create once per recording: a second call while the first runs starts nothing and reports the state running, and a call on a recording already transcribed starts nothing and reports the state done with the version that is read."
)

// firstAnswerWait bounds how long a listing in a process that was just started waits for the first answer of the offer,
// so the host keeps a listing of what the sign-in server answers rather than of what the last process kept.
const firstAnswerWait = 5 * time.Second

func newTools(
	transcriber *transcribe.Transcriber, settings *hostsettings.Store, offer *agentoffer.Offer, searcher *websearch.Web,
) (*tools.Registry, error) {
	formats := recording.JoinFormatNames()
	useSentence := "Use transcript_create on a " + formats + " recording of the vault that has no transcript, when its words are needed now."
	registry := tools.New()
	err := tools.Add(registry, tools.Spec{
		Name:  "transcript_create",
		Title: "Transcribe a recording with Numen Compute",
		Description: "Start the transcription of one " + formats + " recording of the vault on the Numen Compute " +
			"server, and return its task id without waiting. The transcript is stored as a text version of the " +
			"recording, which is read and searched once it is written. A file that is not a " + formats +
			" recording is rejected. A recording that is already transcribed is not transcribed again: the call " +
			"returns the state done and the version that is read, the transcript or a version made from it. A " +
			"recording that cannot be read or sent is reported as a failed task in the list of tasks.",
		Effect:       tools.ReadWrite,
		Instructions: []string{useSentence, transcriptSlowSentence, transcriptBackgroundSentence, transcriptOnceSentence},
		IsOffered: func(ctx context.Context) bool {
			return settings.IsTranscriptionOffered() && isComputeOffered(ctx, offer)
		},
	}, func(ctx context.Context, in api.TranscriptCreateInput) (api.TranscriptCreateOutput, error) {
		return createTranscript(ctx, transcriber, in)
	})
	// gomutants:disable-next-line BRANCH_IF reason="the tool spec is constant and valid, so transcript_create is always added and the branch never runs"
	if err != nil {
		return nil, err
	}
	return registry, webwire.Add(registry, searcher, func(ctx context.Context) bool { return isComputeOffered(ctx, offer) })
}

func isComputeOffered(ctx context.Context, offer *agentoffer.Offer) bool {
	wait, cancel := context.WithTimeout(ctx, firstAnswerWait)
	defer cancel()
	offer.WaitFirstAnswer(wait)
	return offer.IsAvailable()
}

func createTranscript(ctx context.Context, transcriber *transcribe.Transcriber, in api.TranscriptCreateInput) (api.TranscriptCreateOutput, error) {
	outcome, err := transcriber.Create(ctx, domain.VaultID(tools.GetVault(ctx)), in.Path)
	if err != nil {
		return api.TranscriptCreateOutput{}, err
	}
	return api.TranscriptCreateOutput{
		TaskID: outcome.TaskID, Path: outcome.Path, State: getStateWord(outcome.State), Version: string(outcome.Version),
	}, nil
}

func getStateWord(state transcribe.State) string {
	switch state {
	case transcribe.StateStarted:
		return "started"
	case transcribe.StateRunning:
		return "running"
	case transcribe.StateDone:
		return "done"
	}
	return ""
}
