package cards

import (
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/edit"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/ports"
)

// Config is what the scenarios on the notes of a card are built over. Index brings the notes a
// write changed up to date in the index. Entropy fills the card ids given to cards that carry none,
// and the identifiers of the notes written.
type Config struct {
	Readers    ports.VaultReaders
	Writers    ports.VaultWriters
	Notes      TypeQueries
	CardModels CardModelQueries
	Links      ports.LinkQueries
	Index      edit.IndexUpdater
	Now        ports.Clock
	Entropy    ports.Entropy
}

// NewAgentRename builds the rename an agent calls, which refuses a vault of many decks.
func NewAgentRename(cfg Config) RenameField {
	return NewRenameField(cfg, MaxDecksPerRename)
}

// NewDeckWriter returns the writer of a deck over cfg, with index as what brings the index up to
// date after a write.
func (cfg Config) NewDeckWriter(index edit.IndexUpdater) ports.DeckWriter {
	return NewWrite(cfg.Readers, cfg.Writers, cfg.Links, index, cfg.Now, cfg.Entropy)
}

// NewLinkWriter returns what points the `links:` entries of a note over cfg, with index as what
// brings the index up to date after a write.
func (cfg Config) NewLinkWriter(index edit.IndexUpdater) ports.LinkWriter {
	return NewWrite(cfg.Readers, cfg.Writers, cfg.Links, index, cfg.Now, cfg.Entropy)
}

// NewCardIDAssigner returns what gives a card id to the cards of a vault that carry none, over cfg,
// with index as what brings the index up to date after a write.
func (cfg Config) NewCardIDAssigner(index edit.IndexUpdater) ports.CardIDAssigner {
	return NewAssignCardIDs(cfg.Notes, NewRead(cfg.Readers, cfg.Links), cfg.NewDeckWriter(index))
}
