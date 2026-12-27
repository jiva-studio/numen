package offerfile_test

import (
	"errors"
	"testing"

	"github.com/jiva-studio/numen/plugins/numen-compute/backend/internal/adapter/offerfile"
)

func TestReadReturnsTheLastAnswer(t *testing.T) {
	dir := t.TempDir()
	file := offerfile.New(func() (string, error) { return dir, nil })

	_, isKeptBefore := file.Read()
	if isKeptBefore {
		t.Error("the file kept an answer before the first write")
	}
	for _, want := range []bool{true, false} {
		if err := file.Write(want); err != nil {
			t.Fatal(err)
		}
		isAvailable, isKept := offerfile.New(func() (string, error) { return dir, nil }).Read()
		if !isKept || isAvailable != want {
			t.Errorf("the file read %v (kept %v) after %v", isAvailable, isKept, want)
		}
	}
}

func TestWithoutADataFolderNothingIsStored(t *testing.T) {
	file := offerfile.New(func() (string, error) { return "", errors.New("the host granted no directory") })

	if err := file.Write(true); err != nil {
		t.Fatal(err)
	}
	if _, isKept := file.Read(); isKept {
		t.Error("the file kept an answer without a data folder")
	}
}
