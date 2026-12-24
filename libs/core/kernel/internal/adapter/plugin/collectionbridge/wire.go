package collectionbridge

import "github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"

type locator struct {
	SourceID   string `json:"chatId"`
	Selector   string `json:"selector"`
	Generation int64  `json:"generation"`
	Revision   int64  `json:"revision"`
	Start      int64  `json:"start"`
	Length     int64  `json:"length"`
	Hash       string `json:"hash"`
}

type readRequest struct {
	VaultID  string    `json:"vaultId"`
	Locators []locator `json:"locators"`
}

type readResponse struct {
	Texts  []string `json:"texts"`
	Titles []string `json:"titles"`
}

func newRequest(scope plugin.CollectionScope, hits []plugin.CollectionHit) readRequest {
	request := readRequest{VaultID: string(scope.VaultID), Locators: make([]locator, len(hits))}
	for i, hit := range hits {
		request.Locators[i] = locator{
			SourceID: hit.SourceID, Selector: hit.Selector, Generation: scope.Generation, Revision: hit.Revision,
			Start: hit.Start, Length: hit.Length, Hash: hit.Hash,
		}
	}
	return request
}
