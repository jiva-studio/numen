package compute

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/jiva-studio/numen/plugins/connections-compute/backend/domain/chatmodel"
	"github.com/jiva-studio/numen/plugins/connections-compute/backend/domain/session"
)

// modelsPath is the path of the list of models under the address of the server.
const modelsPath = "/v1/models"

type modelsAnswer struct {
	Data []struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	} `json:"data"`
}

// ListModels returns the chat models the server at address offers, in its order: asked with the session of token,
// those the account may use; asked with an empty token, the public list, sent with no Authorization. Its errors are
// those of EmbedTexts.
func (s *Server) ListModels(ctx context.Context, address, token string) ([]chatmodel.Model, error) {
	destination, err := getEndpointAt(address, modelsPath)
	if err != nil {
		return nil, err
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, destination, http.NoBody)
	if err != nil {
		return nil, err
	}
	request.Header.Set("Accept", "application/json")
	if token != "" {
		request.Header.Set("Authorization", "Bearer "+token)
	}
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
	return readModels(response)
}

func readModels(response *http.Response) ([]chatmodel.Model, error) {
	// gomutants:disable-next-line INTEGER_INCREMENT reason="reading one byte or two past the limit both find the answer longer than the limit, so it is refused alike"
	data, err := io.ReadAll(io.LimitReader(response.Body, maxResponseBytes+1))
	if err != nil {
		return nil, errors.Join(session.ErrUnreachable, err)
	}
	var answer modelsAnswer
	if len(data) > maxResponseBytes || json.Unmarshal(data, &answer) != nil {
		return nil, errInvalidModels
	}
	models := make([]chatmodel.Model, 0, len(answer.Data))
	for _, one := range answer.Data {
		if one.ID != "" {
			models = append(models, chatmodel.Model{ID: one.ID, Title: cmp.Or(one.Name, one.ID)})
		}
	}
	return models, nil
}

// errInvalidModels means the server answered something that is not a list of models.
var errInvalidModels = errors.New("the Compute server answered no list of models")
