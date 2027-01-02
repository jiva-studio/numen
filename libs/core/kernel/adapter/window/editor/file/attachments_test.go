package file_test

import (
	"bytes"
	"context"
	"errors"
	"testing"

	"connectrpc.com/connect"

	"github.com/jiva-studio/numen/libs/shared/note/domain"
	"github.com/jiva-studio/numen/libs/shared/note/edit"
	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"

	filewindow "github.com/jiva-studio/numen/libs/core/kernel/adapter/window/editor/file"
	windowdomain "github.com/jiva-studio/numen/libs/core/kernel/domain/window"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultreader"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaulttest"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultwriter"
	"github.com/jiva-studio/numen/libs/core/kernel/port/vaultport"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/file"
)

func newAttachments(v domain.Vault, index edit.IndexUpdater, admission vaultport.WriteAdmission) *filewindow.Attachments {
	writers := vaultwriter.VaultWriters{Locks: vaultwriter.NewLocks()}
	read := file.NewReadAttachment(file.NewReadFile(vaultreader.Readers{}, writers), nil)
	create := file.NewCreateAttachment(file.NewCreateFile(writers, index), nil, admission)
	return filewindow.NewAttachments(window{vault: v}, read, create, func(bool, error) {})
}

func createBytes(t *testing.T, service *filewindow.Attachments, path string, content []byte) *v1.CreateFileBytesResponse {
	t.Helper()
	answer, err := service.CreateFileBytes(t.Context(), connect.NewRequest(&v1.CreateFileBytesRequest{Path: path, Content: content}))
	if err != nil {
		t.Fatal(err)
	}
	return answer.Msg
}

func TestAnAttachmentIsReadAsBytesAndCannotBeOverwritten(t *testing.T) {
	v := vaulttest.NewVault(t, nil)
	service := newAttachments(v, indexNothing, nil)
	path := "Images/Фотография #1.png"
	content := []byte{0, 255, 128, 10, 13}
	if answer := createBytes(t, service, path, content); answer.GetError() != v1.ErrorCode_ERROR_CODE_UNSPECIFIED {
		t.Fatal(answer)
	}
	if answer := createBytes(t, service, path, []byte("other")); answer.GetError() != v1.ErrorCode_ERROR_CODE_ALREADY_EXISTS {
		t.Fatal(answer)
	}
	read, err := service.ReadFileBytes(t.Context(), connect.NewRequest(&v1.ReadFileBytesRequest{Path: path}))
	if err != nil || !bytes.Equal(read.Msg.GetContent(), content) {
		t.Fatalf("read %v with %v", read, err)
	}
}

func TestAnAttachmentPathMustBeInsideTheVault(t *testing.T) {
	service := newAttachments(vaulttest.NewVault(t, nil), indexNothing, nil)
	for _, path := range []string{"../outside.png", "/outside.png", "Notes/../image.png", ".numen/data.png", "a\\b.png"} {
		created, err := service.CreateFileBytes(t.Context(), connect.NewRequest(&v1.CreateFileBytesRequest{Path: path, Content: []byte("image")}))
		if err == nil && created.Msg.GetError() == v1.ErrorCode_ERROR_CODE_UNSPECIFIED {
			t.Errorf("created %q", path)
		}
		read, err := service.ReadFileBytes(t.Context(), connect.NewRequest(&v1.ReadFileBytesRequest{Path: path}))
		if err != nil || read.Msg.GetError() == v1.ErrorCode_ERROR_CODE_UNSPECIFIED {
			t.Errorf("read %q as %v with %v", path, read, err)
		}
	}
}

func TestAnAttachmentCannotBeCreatedInAReadOnlyVault(t *testing.T) {
	v := vaulttest.NewVault(t, nil)
	v.ManagedBy = "md.numen.provider"
	service := newAttachments(v, indexNothing, nil)
	if answer := createBytes(t, service, "a.png", []byte("image")); answer.GetError() != v1.ErrorCode_ERROR_CODE_READ_ONLY {
		t.Fatal(answer)
	}
}

func TestTheFileRemainsCreatedWhenTheIndexFails(t *testing.T) {
	v := vaulttest.NewVault(t, nil)
	service := newAttachments(v, func(context.Context, domain.Vault, []string) error {
		return errors.New("index unavailable")
	}, nil)
	answer := createBytes(t, service, "a.png", []byte("image"))
	if answer.GetError() != v1.ErrorCode_ERROR_CODE_UNSPECIFIED || !answer.GetIsIndexOutdated() || readDisk(t, v, "a.png") != "image" {
		t.Fatal(answer)
	}
}

func TestAClosingWindowRefusesAnAttachment(t *testing.T) {
	service := newAttachments(vaulttest.NewVault(t, nil), indexNothing, func() (func(), error) {
		return nil, windowdomain.ErrClosing
	})
	_, err := service.CreateFileBytes(t.Context(), connect.NewRequest(&v1.CreateFileBytesRequest{Path: "a.png"}))
	if connect.CodeOf(err) != connect.CodeUnavailable {
		t.Fatalf("create during close returned %v", err)
	}
}
