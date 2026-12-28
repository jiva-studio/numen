package newnote

import (
	"errors"
	"fmt"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
)

var (
	// ErrTemplateTooLarge is a template of more than MaxTemplateSize bytes.
	ErrTemplateTooLarge = fmt.Errorf("the template is larger than %d KiB", MaxTemplateSize>>10)

	// ErrTemplateNotText is a template whose bytes are not UTF-8.
	ErrTemplateNotText = errors.New("it is not UTF-8 text")
)

// NameError is a domain.ErrInvalidName with the name asked for and the closest name a file can have.
type NameError struct {
	Name    string
	Allowed string
}

func (e *NameError) Error() string {
	return fmt.Sprintf("%v: %q cannot be a file name, %q can", domain.ErrInvalidName, e.Name, e.Allowed)
}

func (e *NameError) Unwrap() error { return domain.ErrInvalidName }

// NameTakenError is an ErrNameTaken with the path of the note that has the name.
type NameTakenError struct {
	Path string
}

func (e *NameTakenError) Error() string { return ErrNameTaken.Error() + ": " + e.Path }

func (e *NameTakenError) Unwrap() error { return ErrNameTaken }

// InvalidNoteError is an ErrInvalidNote with its reason.
type InvalidNoteError struct {
	Reason error
}

func (e *InvalidNoteError) Error() string { return ErrInvalidNote.Error() + ": " + e.Reason.Error() }

func (e *InvalidNoteError) Unwrap() []error { return []error{ErrInvalidNote, e.Reason} }
