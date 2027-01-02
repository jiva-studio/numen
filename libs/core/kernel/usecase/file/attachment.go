package file

import (
	"context"
	"errors"
	"strings"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/vault"
	"github.com/jiva-studio/numen/libs/core/kernel/port/vaultport"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
	"github.com/jiva-studio/numen/libs/shared/pathscope"
)

// ReadAttachment reads the bytes of a file, fetching a listed file once if it is absent from the device.
type ReadAttachment struct {
	read  *ReadFile
	fetch *FetchFile
}

func NewReadAttachment(read *ReadFile, fetch *FetchFile) *ReadAttachment {
	return &ReadAttachment{read: read, fetch: fetch}
}

func (u *ReadAttachment) Execute(ctx context.Context, v domain.Vault, path string) ([]byte, error) {
	if err := checkAttachmentPath(path); err != nil {
		return nil, err
	}
	file, err := u.read.Execute(ctx, v, path)
	if !errors.Is(err, vault.ErrFileAbsent) || u.fetch == nil {
		return file.Content, err
	}
	if err := u.fetch.Execute(ctx, v, path); err != nil {
		return nil, err
	}
	file, err = u.read.Execute(ctx, v, path)
	return file.Content, err
}

// CreateAttachment reserves a write until the file and its index update are complete.
type CreateAttachment struct {
	create    CreateFile
	absent    vaultport.AbsentFiles
	admission vaultport.WriteAdmission
}

func NewCreateAttachment(create CreateFile, absent vaultport.AbsentFiles, admission vaultport.WriteAdmission) *CreateAttachment {
	return &CreateAttachment{create: create, absent: absent, admission: admission}
}

func (u *CreateAttachment) Execute(ctx context.Context, v domain.Vault, path string, content []byte) error {
	if err := checkAttachmentPath(path); err != nil {
		return err
	}
	release, err := u.admission.Begin()
	if err != nil {
		return err
	}
	defer release()
	if u.absent != nil {
		_, listed, err := u.absent.GetAbsentFile(ctx, v, path)
		if err != nil {
			return err
		}
		if listed {
			return vault.ErrAlreadyExists
		}
	}
	return u.create.Execute(ctx, v, path, content)
}

func checkAttachmentPath(path string) error {
	for part := range strings.SplitSeq(path, "/") {
		if part == "" || pathscope.IsDotElement(part) {
			return vault.ErrOutside
		}
	}
	return domain.CheckPath(path)
}
