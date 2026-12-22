package fakecompute

import (
	"io"
	"net/http"
	"net/url"
	"slices"
)

// ListenPath is the pre-recorded transcription endpoint of Deepgram the fake answers, relative to URL.
const ListenPath = "/v1/listen"

// Utterance is one stretch of speech of an answer of ListenPath, in seconds of the recording.
type Utterance struct {
	Start      float64 `json:"start"`
	End        float64 `json:"end"`
	Transcript string  `json:"transcript"`
}

// GetUtterances returns the utterances every answer of the fake carries until SetUtterances changes them.
func GetUtterances() []Utterance {
	return []Utterance{
		{Start: 0.24, End: 2.5, Transcript: "The spring tide comes twice a month."},
		{Start: 3.1, End: 5.75, Transcript: "The moon pulls the sea."},
	}
}

// ListenRequest is a request of ListenPath: its query, its content type and the bytes of the recording.
type ListenRequest struct {
	Query       url.Values
	ContentType string
	Body        []byte
}

type listenChannel struct {
	Alternatives []listenAlternative `json:"alternatives"`
}

type listenAlternative struct {
	Transcript string `json:"transcript"`
}

type listenResults struct {
	Channels   []listenChannel `json:"channels"`
	Utterances []Utterance     `json:"utterances"`
}

type listenMetadata struct {
	Duration float64 `json:"duration"`
}

type listenAnswer struct {
	Metadata listenMetadata `json:"metadata"`
	Results  listenResults  `json:"results"`
}

// SetUtterances sets the utterances every answer of the fake carries; the duration is the end of the last.
func (s *Server) SetUtterances(utterances []Utterance) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.utterances = slices.Clone(utterances)
}

// ListListenRequests returns the requests of ListenPath that carried the accepted bearer, in order.
func (s *Server) ListListenRequests() []ListenRequest {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.listened)
}

func (s *Server) serveListen(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if r.Header.Get("Authorization") != "Bearer "+s.token {
		writeError(w, http.StatusUnauthorized, "no live session")
		return
	}
	body, err := io.ReadAll(r.Body)
	if err != nil || len(body) == 0 {
		writeError(w, http.StatusBadRequest, "the recording is missing")
		return
	}
	s.listened = append(s.listened, ListenRequest{Query: r.URL.Query(), ContentType: r.Header.Get("Content-Type"), Body: body})
	if s.used+1 > s.limit {
		writeLimit(w, s.limitCode)
		return
	}
	s.used++
	answer := listenAnswer{
		Metadata: listenMetadata{Duration: 0},
		Results:  listenResults{Channels: []listenChannel{{Alternatives: []listenAlternative{{Transcript: ""}}}}, Utterances: slices.Clone(s.utterances)},
	}
	for _, one := range s.utterances {
		answer.Metadata.Duration = max(answer.Metadata.Duration, one.End)
		answer.Results.Channels[0].Alternatives[0].Transcript += one.Transcript + " "
	}
	writeJSON(w, http.StatusOK, answer)
}
