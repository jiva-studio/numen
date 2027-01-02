package searchquery

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"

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
	digest := sha256.New()
	for _, row := range rows {
		// %q quotes the id and the options and prints the keys of a map in order.
		if _, err := fmt.Fprintf(digest, "%q %q\n", row.ConnectionID, row.Options); err != nil {
			return "", err
		}
	}
	return hex.EncodeToString(digest.Sum(nil)), nil
}
