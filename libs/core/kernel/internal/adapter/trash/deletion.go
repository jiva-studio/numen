package trash

import (
	"fmt"
	"os"
)

// Deletion is the trash of a device that keeps nothing a person deleted: what is moved to it is deleted.
type Deletion struct{}

// MoveToTrash deletes the folder with its contents.
func (Deletion) MoveToTrash(path string) error {
	if err := os.RemoveAll(path); err != nil {
		return fmt.Errorf("delete the folder %s: %w", path, err)
	}
	return nil
}
