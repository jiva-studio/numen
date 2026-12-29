package vaultwiring

import (
	"github.com/jiva-studio/numen/libs/core/kernel/adapter/index/vectorfile"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/derivedfile"
	"github.com/jiva-studio/numen/libs/core/kernel/port/vaultport"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/vectorrecipe"
)

// VectorReports receive a vault: Changed one whose files changed on this device, Imported one that got vectors from
// another.
type VectorReports struct {
	Changed, Imported vectorrecipe.VaultReport
}

// VectorFiles are the use cases over the files of vectors, which take one lock over them.
type VectorFiles struct {
	Keep         *vectorrecipe.KeepFiles
	DeleteRecipe *vectorrecipe.DeleteVectorRecipe
	VaultData    *vectorrecipe.DeleteVaultFiles
}

// NewVectorFiles creates the use cases over the files of vectors of the vaults of the list.
func NewVectorFiles(
	c Parts, db *Index, vaults vaultport.VaultList, recipe vectorrecipe.CurrentRecipe, reports VectorReports,
) VectorFiles {
	states, files, format := db.Vaults().VectorFiles(), derivedfile.DataFiles{Options: c.Options}, vectorfile.Codec{}
	lock := vectorrecipe.NewFilesLock(files)
	read := vectorrecipe.NewReadFiles(vectorrecipe.ReadFilesDeps{
		Lock: lock, Files: files, Format: format, States: states, Vectors: states, Recipe: recipe, Report: reports.Imported,
	})
	write := vectorrecipe.NewWriteFiles(vectorrecipe.WriteFilesDeps{
		Lock: lock, Files: files, Format: format, States: states, Vectors: states, Recipe: recipe,
		Clock: c.Clock, Entropy: GetEntropy(), Report: reports.Changed,
	})
	clean := vectorrecipe.NewCleanFiles(vectorrecipe.CleanFilesDeps{
		Lock: lock, Files: files, Format: format, States: states, Used: states, Recipe: recipe,
		Clock: c.Clock, Entropy: GetEntropy(), Report: reports.Changed,
	})
	deletion := vectorrecipe.NewDeleteVectorRecipe(db.Chunks().VectorIndex()).WithFiles(vectorrecipe.DeleteVectorRecipeDeps{
		Vaults: vaults, Lock: lock, Files: files, Format: format, States: states, Report: reports.Changed,
	})
	return VectorFiles{
		Keep:         vectorrecipe.NewKeepFiles(vaults, read, write.Execute, clean.Execute, c.Clock),
		DeleteRecipe: deletion,
		VaultData:    vectorrecipe.NewDeleteVaultFiles(lock, files, states, reports.Changed),
	}
}
