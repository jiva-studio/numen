package picker

import (
	"context"

	"github.com/jiva-studio/numen/libs/core/kernel/port/machineport"
)

// PickedFolder is the folder the user chose. IsChosen is false when the user closed
// the dialog without choosing.
type PickedFolder struct {
	Path     string
	IsChosen bool
}

// ChooseFolder shows this machine's folder dialog with the given title and
// starting folder.
type ChooseFolder struct {
	dialog machineport.FolderDialog
}

func NewChooseFolder(dialog machineport.FolderDialog) ChooseFolder {
	return ChooseFolder{dialog: dialog}
}

// Execute returns the folder the user chose. IsChosen is false when the user
// closed the dialog without choosing.
func (u ChooseFolder) Execute(ctx context.Context, title, startingAt string) (PickedFolder, error) {
	selected, isChosen, err := u.dialog.ChooseFolder(ctx, title, startingAt)
	if err != nil {
		return PickedFolder{}, err
	}
	return PickedFolder{Path: selected, IsChosen: isChosen}, nil
}
