package cloud

import (
	"context"
	"encoding/hex"

	syncv1 "github.com/jiva-studio/numen/libs/shared/syncprotocol/gen/numen/sync/v1"
)

// ReaderChains reads the chains of the readers of the shares of the account.
type ReaderChains struct {
	client readerChainClient
}

type readerChainClient interface {
	GetShareReaderChains(ctx context.Context, id []byte, roots [][]byte) ([]*syncv1.ShareReaderChain, error)
}

// NewReaderChains returns the reader of the chains over the cloud operations.
func NewReaderChains(client readerChainClient) *ReaderChains { return &ReaderChains{client: client} }

// GetReaderChains returns the chain the server stores for each active reader of the share among the roots, by the hex
// of the root. The server leaves out a root that is not an active reader with a chain.
func (r *ReaderChains) GetReaderChains(ctx context.Context, id []byte, roots [][]byte) (map[string][]byte, error) {
	served, err := r.client.GetShareReaderChains(ctx, id, roots)
	if err != nil {
		return nil, classifyShareError(err)
	}
	chains := make(map[string][]byte, len(served))
	for _, chain := range served {
		chains[hex.EncodeToString(chain.GetReaderRootSignKey())] = chain.GetChain()
	}
	return chains, nil
}
