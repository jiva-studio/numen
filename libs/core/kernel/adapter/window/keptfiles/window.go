package keptfiles

import (
	"github.com/jiva-studio/numen/libs/core/kernel/domain/searchsource"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/vector"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/indexing"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

// Describer describes the vectors of a search source.
type Describer interface {
	Describe() searchsource.Description
}

// Window is what a window gives the keeping of the files once it is built. It is set before the keeping starts.
type Window struct {
	Source    Describer
	WriteWake indexing.WriteWake
}

// GetCurrentRecipe returns the recipe of the search source, and false where there is none.
func (w *Window) GetCurrentRecipe() (vector.Recipe, bool) {
	if w.Source == nil {
		return vector.Recipe{}, false
	}
	described := w.Source.Describe()
	recipe := vector.Recipe{Key: described.Recipe(), Name: described.String(), Width: described.Width}
	return recipe, described.IsDescribed()
}

// ReportImported schedules the vector pass of a vault that got vectors from another device.
func (w *Window) ReportImported(vaultID domain.VaultID) { w.WriteWake.ReportWrites(vaultID, nil) }
