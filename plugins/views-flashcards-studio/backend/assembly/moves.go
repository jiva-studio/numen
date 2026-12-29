package assembly

import (
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/ports"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/usecase/flashcards"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/usecase/reloads"
)

// GetMoves returns the changes of the index of the vault, and those of the logs of answers of every vault.
func (r ReviewUseCases) GetMoves(vault ports.HostVault, tickers ports.Tickers) reloads.Moves {
	changes := flashcards.NewLogChanges(r.Log.Stores, r.Runs, vault.Selector.GetVaults)
	return reloads.WithAnswers(vault.Index, tickers, changes.HasNew)
}
