package segments

import (
	"encoding/json"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
)

// cfiSelector locates a segment in a book: CFI is an EPUB Canonical Fragment Identifier.
type cfiSelector struct {
	CFI string `json:"cfi,omitempty"`
}

func (s cfiSelector) encode() domain.Selector {
	raw, _ := json.Marshal(s) //nolint:errcheck,errchkjson // a struct of one string field always marshals
	return domain.Selector(raw)
}
