package compute

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"math"
	"net/http"
	"net/url"

	"github.com/jiva-studio/numen/plugins/connections-compute/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/connections-compute/backend/domain/transcript"
)

// listenPath is the pre-recorded transcription endpoint of Deepgram, which the server passes on as it is.
const listenPath = "/v1/listen"
const listenQueryTrue = "true"

// errInvalidTranscript means the server answered something that is not a transcript of Deepgram.
var errInvalidTranscript = errors.New("the Compute server answered no transcript")

func getListenQuery() url.Values {
	// Nova-3 in its many-language mode follows a speaker who changes language within a sentence; utterances cut the
	// speech at its pauses.
	return url.Values{
		"model":        {"nova-3"},
		"language":     {"multi"},
		"smart_format": {listenQueryTrue},
		"utterances":   {listenQueryTrue},
	}
}

type listenAnswer struct {
	Results *struct {
		Utterances []struct {
			Start      float64 `json:"start"`
			End        float64 `json:"end"`
			Transcript string  `json:"transcript"`
		} `json:"utterances"`
	} `json:"results"`
}

// TranscribeRecording sends the recording as it is as the body of /v1/listen of the server at address with the session
// of token and returns the stretches of speech the server heard, in order. Its errors are those of EmbedTexts.
func (s *Server) TranscribeRecording(ctx context.Context, address, token string, recording transcript.Recording) ([]transcript.Cue, error) {
	destination, err := getEndpointAt(address, listenPath)
	if err != nil {
		return nil, err
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, destination+"?"+getListenQuery().Encode(), bytes.NewReader(recording.Content))
	if err != nil {
		return nil, err
	}
	request.Header.Set("Accept", "application/json")
	request.Header.Set("Content-Type", recording.ContentType)
	request.Header.Set("Authorization", "Bearer "+token)
	response, err := s.http.Do(request)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, errors.Join(session.ErrUnreachable, err)
	}
	defer closeBody(response.Body)
	// gomutants:disable-next-line EXPRESSION_REMOVE,INTEGER_DECREMENT reason="net/http reads a 1xx answer as interim and no upgrade is asked for, so a final status below 200 never arrives"
	if response.StatusCode < 200 || response.StatusCode > 299 {
		return nil, readStatus(response)
	}
	// gomutants:disable-next-line INTEGER_INCREMENT reason="reading one byte or two past the limit both find the answer longer than the limit, so it is refused alike"
	data, err := io.ReadAll(io.LimitReader(response.Body, maxResponseBytes+1))
	if err != nil {
		return nil, errors.Join(session.ErrUnreachable, err)
	}
	var answer listenAnswer
	if len(data) > maxResponseBytes || json.Unmarshal(data, &answer) != nil || answer.Results == nil {
		return nil, errInvalidTranscript
	}
	cues := make([]transcript.Cue, 0, len(answer.Results.Utterances))
	for _, one := range answer.Results.Utterances {
		cues = append(cues, transcript.Cue{Text: one.Transcript, From: convertToMilliseconds(one.Start), To: convertToMilliseconds(one.End)})
	}
	return cues, nil
}

func convertToMilliseconds(seconds float64) int {
	return int(math.Round(max(seconds, 0) * 1000))
}
