package offerfile_test

import (
	"errors"
	"testing"

	"github.com/jiva-studio/numen/plugins/numen-compute/backend/internal/adapter/offerfile"
)

func TestTheFileGivesBackTheAnswerWrittenLast(t *testing.T) {
	dir := t.TempDir()
	file := offerfile.New(func() (string, error) { return dir, nil })

	_, isKeptBefore := file.Read()
	if err := file.Write(true); err != nil {
		t.Fatal(err)
	}
	if err := file.Write(false); err != nil {
		t.Fatal(err)
	}
	isAvailable, isKept := offerfile.New(func() (string, error) { return dir, nil }).Read()

	if isKeptBefore || !isKept || isAvailable {
		t.Errorf("the file read %v (kept %v) after true then false, and kept %v before, want false, kept, and nothing before", isAvailable, isKept, isKeptBefore)
	}
}

func TestWithoutADataFolderNothingIsKept(t *testing.T) {
	file := offerfile.New(func() (string, error) { return "", errors.New("the host granted no directory") })

	if err := file.Write(true); err != nil {
		t.Fatal(err)
	}
	if _, isKept := file.Read(); isKept {
		t.Error("the file kept an answer without a data folder")
	}
}
