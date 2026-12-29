package relevance

import (
	"context"

	"github.com/jiva-studio/numen/plugins/tools-search-relevance/backend/domain/calibration"
)

// Record is what the plugin keeps for one vault under one recipe: the floor a person set, if any, and
// the last measurement. The statistics of a measurement are kept here and nowhere else.
type Record struct {
	Recipe      string
	IsManual    bool
	ManualFloor float64
	Calibration *calibration.Calibration
}

// Records keeps the record of each recipe of one vault.
type Records interface {
	// Read returns the record kept for the recipe, and false where none is kept.
	Read(ctx context.Context, recipe string) (Record, bool, error)
	// Write keeps the record, replacing the one kept for its recipe.
	Write(ctx context.Context, record Record) error
}

// Folder is the part of the plugin's folder in the store of a vault that the records use.
type Folder interface {
	Read(ctx context.Context, name string) ([]byte, error)
	Write(ctx context.Context, name string, content []byte) error
	Delete(ctx context.Context, name string) error
}
