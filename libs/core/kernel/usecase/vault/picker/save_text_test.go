package picker_test

import (
	"context"
	"errors"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/machine"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/vault/picker"
)

type saveDialog struct {
	path     string
	isChosen bool
	fails    error
	name     string
	accept   []string
}

func (d *saveDialog) ChooseSaveFile(_ context.Context, _, name string, accept []string) (string, bool, error) {
	d.name, d.accept = name, accept
	return d.path, d.isChosen, d.fails
}

type textFiles struct {
	fails   error
	written map[string]string
}

func (f *textFiles) WriteText(_ context.Context, path, text string) error {
	if f.fails != nil {
		return f.fails
	}
	if f.written == nil {
		f.written = map[string]string{}
	}
	f.written[path] = text
	return nil
}

func TestSaveTextWritesTheTextWhereThePersonChose(t *testing.T) {
	dialog := &saveDialog{path: "/chosen/account.json", isChosen: true}
	files := &textFiles{}

	saved, err := picker.NewSaveText(dialog, files).Execute(t.Context(), picker.TextFile{
		Title: "Save", Name: "account.json", Extension: ".json", Content: `{"a":1}`,
	})
	if err != nil {
		t.Fatal(err)
	}
	if !saved.IsSaved || saved.Path != "/chosen/account.json" {
		t.Errorf("the answer is %+v", saved)
	}
	if got := files.written["/chosen/account.json"]; got != `{"a":1}` {
		t.Errorf("the file holds %q", got)
	}
	if dialog.name != "account.json" || len(dialog.accept) != 1 || dialog.accept[0] != ".json" {
		t.Errorf("the dialog proposed %q and offered %v", dialog.name, dialog.accept)
	}
}

func TestSaveTextOffersEveryFileWithoutAnExtension(t *testing.T) {
	dialog := &saveDialog{}

	if _, err := picker.NewSaveText(dialog, &textFiles{}).Execute(t.Context(), picker.TextFile{Name: "notes"}); err != nil {
		t.Fatal(err)
	}
	if len(dialog.accept) != 0 {
		t.Errorf("the dialog offered %v", dialog.accept)
	}
}

func TestSaveTextWritesNothingWhenThePersonClosedTheDialog(t *testing.T) {
	files := &textFiles{}

	saved, err := picker.NewSaveText(&saveDialog{path: "/chosen/account.json"}, files).Execute(t.Context(), picker.TextFile{Content: "x"})
	if err != nil || saved.IsSaved {
		t.Fatalf("the answer is %+v, %v", saved, err)
	}
	if len(files.written) != 0 {
		t.Errorf("files were written: %v", files.written)
	}
}

func TestSaveTextReportsADialogThisMachineCannotShow(t *testing.T) {
	files := &textFiles{}

	_, err := picker.NewSaveText(&saveDialog{fails: machine.ErrNoFolderDialog}, files).Execute(t.Context(), picker.TextFile{})
	if !errors.Is(err, machine.ErrNoFolderDialog) {
		t.Errorf("the error is %v", err)
	}
	if len(files.written) != 0 {
		t.Errorf("files were written: %v", files.written)
	}
}

func TestSaveTextReportsAFileThatCannotBeWritten(t *testing.T) {
	failure := errors.New("disk full")

	saved, err := picker.NewSaveText(&saveDialog{path: "/chosen/a.json", isChosen: true}, &textFiles{fails: failure}).Execute(t.Context(), picker.TextFile{})
	if !errors.Is(err, failure) || saved.IsSaved {
		t.Errorf("the answer is %+v, %v", saved, err)
	}
}
