package compute

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"time"

	"github.com/jiva-studio/numen/plugins/numen-compute/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/domain/usage"
)

// usagePath is the path of the usage of the account under the address of the server.
const usagePath = "/v1/usage"

type usageAnswer struct {
	UsedPercent *int      `json:"used_percent"`
	ResetAt     time.Time `json:"reset_at"`
}

// errInvalidUsage means the server answered something that is not a percent and a reset time.
var errInvalidUsage = errors.New("the Compute server answered no usage of the allowance")

// GetUsage returns the usage of the account of the session of token, which the server at address counts. Its errors are
// those of EmbedTexts.
func (s *Server) GetUsage(ctx context.Context, address, token string) (usage.Usage, error) {
	destination, err := getEndpointAt(address, usagePath)
	if err != nil {
		return usage.Usage{}, err
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, destination, http.NoBody)
	if err != nil {
		return usage.Usage{}, err
	}
	request.Header.Set("Accept", "application/json")
	request.Header.Set("Authorization", "Bearer "+token)
	response, err := s.http.Do(request)
	if err != nil {
		if ctx.Err() != nil {
			return usage.Usage{}, ctx.Err()
		}
		return usage.Usage{}, errors.Join(session.ErrUnreachable, err)
	}
	defer closeBody(response.Body)
	if response.StatusCode < 200 || response.StatusCode > 299 {
		return usage.Usage{}, readStatus(response)
	}
	return readUsage(response.Body)
}

func readUsage(body io.Reader) (usage.Usage, error) {
	// gomutants:disable-next-line INTEGER_INCREMENT reason="reading one byte or two past the limit both find the answer longer than the limit, so it is refused alike"
	data, err := io.ReadAll(io.LimitReader(body, maxResponseBytes+1))
	if err != nil {
		return usage.Usage{}, errors.Join(session.ErrUnreachable, err)
	}
	var answer usageAnswer
	if len(data) > maxResponseBytes || json.Unmarshal(data, &answer) != nil {
		return usage.Usage{}, errInvalidUsage
	}
	if answer.UsedPercent == nil || *answer.UsedPercent < 0 || *answer.UsedPercent > 100 || answer.ResetAt.IsZero() {
		return usage.Usage{}, errInvalidUsage
	}
	return usage.Usage{Percent: *answer.UsedPercent, ResetsAt: answer.ResetAt}, nil
}
