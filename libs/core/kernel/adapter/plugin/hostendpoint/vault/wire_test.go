package vault

import (
	"errors"
	"fmt"
	"testing"
	"time"

	"connectrpc.com/connect"

	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"

	"github.com/jiva-studio/numen/libs/shared/note/domain"
	"github.com/jiva-studio/numen/libs/shared/note/edit"
)

func TestAnErrorTheHostCannotNameIsInternal(t *testing.T) {
	_, err := answer(t.Context(), errors.New("the disk is gone"))

	if connect.CodeOf(err) != connect.CodeInternal {
		t.Errorf("the failure was %v", err)
	}
}

func TestAFingerprintCarriesWhetherTheFileIsANote(t *testing.T) {
	for _, kind := range []domain.SourceKind{domain.KindNote, domain.KindFile} {
		got := readFileStat(writeFileStat(domain.FileStat{Path: "B.sample", Kind: kind, Size: 3, ModTime: time.Unix(5, 6)}))

		if got.Kind != kind || got.Path != "B.sample" || !got.ModTime.Equal(time.Unix(5, 6)) {
			t.Errorf("got %+v, want the kind %q", got, kind)
		}
	}
	if got := readFileStat(&v1.FileStat{}); got.Kind != "" {
		t.Errorf("got %+v, want a fingerprint naming no file to have no kind", got)
	}
}

func TestAFolderAtThePathHasItsOwnCodeApartFromNotANote(t *testing.T) {
	for want, failure := range map[v1.ErrorCode]error{
		v1.ErrorCode_ERROR_CODE_IS_FOLDER:  fmt.Errorf("Projects: %w", edit.ErrIsFolder),
		v1.ErrorCode_ERROR_CODE_NOT_A_NOTE: fmt.Errorf(".Projects/Plan.md: %w", edit.ErrNotANote),
	} {
		code, err := answer(t.Context(), failure)

		if err != nil || code != want {
			t.Errorf("%v was answered with %s (%v), want %s", failure, code, err, want)
		}
	}
}
