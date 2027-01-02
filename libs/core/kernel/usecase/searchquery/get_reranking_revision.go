package searchquery

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"

	settingsdomain "github.com/jiva-studio/numen/libs/core/kernel/domain/settings"
	"github.com/jiva-studio/numen/libs/shared/rerank"
)

// GetRerankingRevision returns the revision of the rows of the Reranking setting.
type GetRerankingRevision struct {
	rows RerankRows
}

// Execute returns a digest of the connections and options of the rows in the order of use, and empty text
// with no row.
func (u *GetRerankingRevision) Execute() (string, error) {
	rows, err := u.rows.ListRows(settingsdomain.AppOwner, rerank.Operation)
	if err != nil || len(rows) == 0 {
		return "", err
	}
	type service struct {
		ConnectionID string            `json:"connectionId"`
		Options      map[string]string `json:"options"`
	}
	services := make([]service, len(rows))
	for i, row := range rows {
		services[i] = service{ConnectionID: row.ConnectionID, Options: row.Options}
	}
	raw, err := json.Marshal(services)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:]), nil
}
