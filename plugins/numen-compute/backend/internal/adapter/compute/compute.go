// Package compute is the Compute server, reached through its OpenAI-compatible endpoints of embeddings, chat
// completions and models, the pre-recorded transcription endpoint of Deepgram, and the search and page reading
// endpoints of Perplexity, with the session of this device as the bearer.
package compute

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/jiva-studio/numen/libs/shared/netaddr"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/domain/embedding"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/domain/session"
)

const (
	// embeddingsPath is the path of the embeddings endpoint under the address of the server.
	embeddingsPath = "/v1/embeddings"
	// maxResponseBytes bounds the answer that is read into memory.
	maxResponseBytes = 64 << 20
)

// errInvalidAnswer means the server answered something that is not one vector for each text.
var errInvalidAnswer = errors.New("the Compute server answered no vector for each text")

// Server is the Compute server, at the address each call names.
type Server struct {
	http *http.Client
}

// New returns the server reached with httpClient. An address a call names must be https, or http on this computer:
// the session never goes to another host in clear text.
func New(httpClient *http.Client) *Server {
	return &Server{http: httpClient}
}

type embedBody struct {
	Model string   `json:"model"`
	Input []string `json:"input"`
}

type embedAnswer struct {
	Data []struct {
		Index     *int      `json:"index"`
		Embedding []float32 `json:"embedding"`
	} `json:"data"`
	Model string `json:"model"`
}

// EmbedTexts returns the vectors of the texts of the batch, made at the server at address with the session of token.
// A refused session is session.ErrUnauthenticated, a reached limit a session.LimitReachedError and a server that does
// not answer session.ErrUnreachable.
func (s *Server) EmbedTexts(ctx context.Context, address, token string, batch embedding.Batch) (embedding.Vectors, error) {
	destination, err := getEndpointAt(address, embeddingsPath)
	if err != nil {
		return embedding.Vectors{}, err
	}
	body, err := json.Marshal(embedBody{Model: batch.Model, Input: batch.Texts})
	// gomutants:disable-next-line BRANCH_IF reason="the body holds only a string and a list of strings, which json.Marshal never fails on"
	if err != nil {
		return embedding.Vectors{}, err
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, destination, bytes.NewReader(body))
	if err != nil {
		return embedding.Vectors{}, err
	}
	request.Header.Set("Accept", "application/json")
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Authorization", "Bearer "+token)
	response, err := s.http.Do(request)
	if err != nil {
		if ctx.Err() != nil {
			return embedding.Vectors{}, ctx.Err()
		}
		return embedding.Vectors{}, errors.Join(session.ErrUnreachable, err)
	}
	defer closeBody(response.Body)
	if response.StatusCode < 200 || response.StatusCode > 299 {
		return embedding.Vectors{}, readStatus(response)
	}
	// gomutants:disable-next-line INTEGER_INCREMENT reason="reading one byte or two past the limit both find the answer longer than the limit, so it is refused alike"
	data, err := io.ReadAll(io.LimitReader(response.Body, maxResponseBytes+1))
	if err != nil {
		return embedding.Vectors{}, errors.Join(session.ErrUnreachable, err)
	}
	var answer embedAnswer
	if len(data) > maxResponseBytes || json.Unmarshal(data, &answer) != nil {
		return embedding.Vectors{}, errInvalidAnswer
	}
	vectors, err := readVectors(answer, len(batch.Texts))
	if err != nil {
		return embedding.Vectors{}, err
	}
	return embedding.Vectors{Model: answer.Model, Vectors: vectors}, nil
}

func readVectors(answer embedAnswer, count int) ([][]float32, error) {
	if len(answer.Data) != count {
		return nil, errInvalidAnswer
	}
	vectors := make([][]float32, count)
	for position, one := range answer.Data {
		index := position
		if one.Index != nil {
			index = *one.Index
		}
		if index < 0 || index >= len(vectors) || vectors[index] != nil || len(one.Embedding) == 0 {
			return nil, errInvalidAnswer
		}
		vectors[index] = one.Embedding
	}
	return vectors, nil
}

func getEndpointAt(address, path string) (string, error) {
	parsed, err := url.Parse(address)
	if err != nil || (parsed.Scheme != "https" && (parsed.Scheme != "http" || !netaddr.IsLoopbackHost(parsed.Hostname()))) {
		return "", session.ErrInsecureAddress
	}
	parsed.RawQuery, parsed.Fragment, parsed.RawPath = "", "", ""
	parsed.Path = strings.TrimSuffix(parsed.Path, "/") + path
	return parsed.String(), nil
}

// maxErrorBytes bounds the body of a refusal that is read for its reset_at, its code and its message.
const maxErrorBytes = 64 << 10

// refusalAnswer is the body of a refusal.
type refusalAnswer struct {
	ResetAt time.Time    `json:"reset_at"`
	Error   refusalError `json:"error"`
}

// refusalError is the error of a refusal or of a failure inside a stream: its code, kept raw because a refusal of the
// Compute server names a string and an error passed on from OpenRouter a number, its message, and for an error of a
// provider behind OpenRouter the provider and its own answer.
type refusalError struct {
	Code     json.RawMessage `json:"code"`
	Message  string          `json:"message"`
	Metadata struct {
		ProviderName string          `json:"provider_name"`
		Raw          json.RawMessage `json:"raw"`
	} `json:"metadata"`
}

// maxDescribedBytes bounds each text of a refusal that an error carries.
const maxDescribedBytes = 500

func (e refusalError) describe() string {
	var parts []string
	for _, one := range []string{string(e.Code), e.Message, e.Metadata.ProviderName, string(e.Metadata.Raw)} {
		if one = strings.TrimSpace(one); one != "" && one != "null" {
			parts = append(parts, cutText(one, maxDescribedBytes))
		}
	}
	return strings.Join(parts, " ")
}

func cutText(text string, limit int) string {
	if len(text) <= limit {
		return text
	}
	return strings.ToValidUTF8(text[:limit], "") + "…"
}

// modelNotInPlan is the code, as JSON, of the refusal of a chat model the account may not use without a plan.
const modelNotInPlan = `"MODEL_NOT_IN_PLAN"`

// freePoolExhausted is the code, as JSON, of the refusal of a free call once the free use of all accounts is spent for
// the day.
const freePoolExhausted = `"FREE_POOL_EXHAUSTED"`

func readStatus(response *http.Response) error {
	answer := readRefusal(response)
	status := fmt.Errorf("the Compute server answered %s", response.Status)
	if described := answer.Error.describe(); described != "" {
		status = fmt.Errorf("the Compute server answered %s: %s", response.Status, described)
	}
	switch code := response.StatusCode; {
	case code == http.StatusForbidden && string(answer.Error.Code) == modelNotInPlan:
		return errors.Join(session.ErrModelNotInPlan, status)
	case code == http.StatusUnauthorized || code == http.StatusForbidden:
		return errors.Join(session.ErrUnauthenticated, status)
	case code == http.StatusTooManyRequests:
		if answer.ResetAt.IsZero() {
			return errors.Join(session.ErrUnreachable, status)
		}
		return errors.Join(session.LimitReachedError{Until: answer.ResetAt, IsFreeUsePaused: string(answer.Error.Code) == freePoolExhausted}, status)
	case code >= http.StatusInternalServerError:
		return errors.Join(session.ErrUnreachable, status)
	}
	return status
}

func readRefusal(response *http.Response) refusalAnswer {
	var answer refusalAnswer
	data, err := io.ReadAll(io.LimitReader(response.Body, maxErrorBytes))
	if err != nil || json.Unmarshal(data, &answer) != nil {
		return refusalAnswer{}
	}
	return answer
}

func closeBody(body io.Closer) {
	// gomutants:disable-next-line BRANCH_IF,CONDITIONALS_NEGATION reason="the branch returns where the function ends, so skipping it or inverting its condition ends the function at the same point"
	if err := body.Close(); err != nil {
		return
	}
}
