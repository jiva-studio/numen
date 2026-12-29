package textversion_test

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	textdomain "github.com/jiva-studio/numen/libs/core/kernel/domain/text"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/textversion"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

func (s *scene) sendText(t *testing.T, to *scene, name string) {
	t.Helper()
	raw, err := os.ReadFile(s.getTextPath(name))
	if err != nil {
		t.Fatal(err)
	}
	to.writeTextFile(t, name, raw)
}

func (s *scene) writeTextFile(t *testing.T, name string, raw []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(s.getTextPath(name)), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(s.getTextPath(name), raw, 0o600); err != nil {
		t.Fatal(err)
	}
}

func (s *scene) newReadFiles() *textversion.ReadFiles {
	return textversion.NewReadFiles(s.versions.Texts, s.versions.Changes)
}

func readArrivedFiles(t *testing.T, s *scene, read *textversion.ReadFiles) []error {
	t.Helper()
	skipped, err := read.Execute(t.Context(), s.vault)
	if err != nil {
		t.Fatal(err)
	}
	return skipped
}

func TestReadFilesMakesTheArrivedTextLive(t *testing.T) {
	t.Parallel()
	computer, phone := newScene(t), newScene(t)
	computer.runEntry(t, ocr)
	id, words := computer.getLiveVersion(t)
	name := computer.stores.ListFiles(t)[0]
	phone.recordScan(t)
	computer.sendText(t, phone, name)
	read := phone.newReadFiles()

	readArrivedFiles(t, phone, read)

	phone.requireLive(t, "after the text arrived", id, words)
	if changed := phone.listener.take(); !slices.Equal(changed, []string{scanPath}) {
		t.Errorf("the changed files are %v, want the scan", changed)
	}
	readArrivedFiles(t, phone, read)
	if changed := phone.listener.take(); len(changed) != 0 {
		t.Errorf("a second reading reported %v", changed)
	}
}

func TestReadFilesDropsTheVersionOfADeletedText(t *testing.T) {
	t.Parallel()
	s := newScene(t)
	s.recordScan(t)
	s.runEntry(t, ocr)
	s.listener.take()
	if err := os.Remove(s.getTextPath(s.stores.ListFiles(t)[0])); err != nil {
		t.Fatal(err)
	}

	readArrivedFiles(t, s, s.newReadFiles())

	s.requireLive(t, "after the text was deleted", "", "")
	if changed := s.listener.take(); !slices.Equal(changed, []string{scanPath}) {
		t.Errorf("the changed files are %v, want the scan", changed)
	}
}

func TestReadFilesReportsADamagedTextOnceAndReadsItsRepair(t *testing.T) {
	t.Parallel()
	computer, phone := newScene(t), newScene(t)
	computer.runEntry(t, ocr)
	id, words := computer.getLiveVersion(t)
	name := computer.stores.ListFiles(t)[0]
	phone.recordScan(t)
	phone.writeTextFile(t, name, []byte("not a text"))
	read := phone.newReadFiles()

	if skipped := readArrivedFiles(t, phone, read); len(skipped) != 1 || !errors.Is(skipped[0], textdomain.ErrDamagedFile) {
		t.Errorf("skipped %v, want the damaged text", skipped)
	}
	if skipped := readArrivedFiles(t, phone, read); len(skipped) != 0 {
		t.Errorf("the second reading reported %v again", skipped)
	}
	if !phone.hasFile(t, name) {
		t.Error("the damaged file was deleted")
	}

	computer.sendText(t, phone, name)
	readArrivedFiles(t, phone, read)
	phone.requireLive(t, "after the repair", id, words)
}

func TestAFileThatCannotBeReadDoesNotStopTheOthers(t *testing.T) {
	t.Parallel()
	computer := newScene(t)
	phone, broken := newFaultyScene(t)
	computer.requestText(t)
	computer.runEntry(t, ocr)
	phone.recordScan(t)
	names := computer.stores.ListFiles(t)
	for _, name := range names {
		computer.sendText(t, phone, name)
	}
	broken.fail("read record " + names[0])
	read := phone.newReadFiles()

	if skipped := readArrivedFiles(t, phone, read); len(skipped) != 1 || !errors.Is(skipped[0], errBroken) {
		t.Errorf("skipped %v, want the one file that cannot be read", skipped)
	}
	if records := phone.stores.ListRecords(t, ""); len(records) != 1 || records[0].Version.File != names[1] {
		t.Errorf("the records are %+v, want the one of %s", records, names[1])
	}
	if skipped := readArrivedFiles(t, phone, read); len(skipped) != 0 {
		t.Errorf("the second reading reported %v again", skipped)
	}

	broken.clear()
	readArrivedFiles(t, phone, read)
	if records := phone.stores.ListRecords(t, ""); len(records) != 2 {
		t.Errorf("the records are %+v, want both once the file can be read", records)
	}
}

func TestATextIsLiveAsSoonAsItsFileCame(t *testing.T) {
	t.Parallel()
	computer, phone := newScene(t), newScene(t)
	computer.runEntry(t, ocr)
	id, words := computer.getLiveVersion(t)
	name := computer.stores.ListFiles(t)[0]
	phone.recordScan(t)
	computer.sendText(t, phone, name)
	read := phone.newReadFiles()

	read.ReadArrived(t.Context(), phone.vault, "embeddings", "embeddings/"+name)
	phone.requireLive(t, "after a file of other data came", "", "")
	read.ReadArrived(t.Context(), phone.vault, textdomain.DataID, textdomain.FilesFolder+"/"+name)

	phone.requireLive(t, "after the text came", id, words)
	if changed := phone.listener.take(); !slices.Equal(changed, []string{scanPath}) {
		t.Errorf("the changed files are %v, want the scan", changed)
	}
	readArrivedFiles(t, phone, read)
	if changed := phone.listener.take(); len(changed) != 0 {
		t.Errorf("the next reading reported %v again", changed)
	}
}

func TestADamagedFileThatCameIsReportedByTheNextReading(t *testing.T) {
	t.Parallel()
	s := newScene(t)
	name := strings.Repeat("a", 64) + textdomain.PartialExtension
	s.writeTextFile(t, name, []byte("not a text"))
	read := s.newReadFiles()

	read.ReadArrived(t.Context(), s.vault, textdomain.DataID, textdomain.FilesFolder+"/"+name)

	if skipped := readArrivedFiles(t, s, read); len(skipped) != 1 || !errors.Is(skipped[0], textdomain.ErrDamagedFile) {
		t.Errorf("skipped %v, want the damaged text", skipped)
	}
}

func TestTheNewerTextOfTwoDevicesIsLiveOnBoth(t *testing.T) {
	t.Parallel()
	computer, phone := newScene(t), newScene(t)
	for _, one := range []*scene{computer, phone} {
		one.recordScan(t)
	}
	computer.putPage(t, "first reading")
	phone.putPage(t, "a draft")
	phone.putPage(t, "second reading")

	for _, pair := range [][2]*scene{{computer, phone}, {phone, computer}} {
		for _, name := range pair[0].stores.ListFiles(t) {
			pair[0].sendText(t, pair[1], name)
		}
	}
	for name, one := range map[string]*scene{"computer": computer, "phone": phone} {
		readArrivedFiles(t, one, one.newReadFiles())
		if _, words := one.getLiveVersion(t); words != "second reading" {
			t.Errorf("the %s has %q live, want the last written text", name, words)
		}
	}
}

func (s *scene) putPage(t *testing.T, words string) {
	t.Helper()
	s.put(t, plugin.TextPut{Segments: []domain.TextSegment{{Text: words}}})
}

func (s *scene) put(t *testing.T, params plugin.TextPut) {
	t.Helper()
	params.Path, params.Key, params.Kind, params.InputHash = scanPath, "scan", kindRecognition, s.getContentHash()
	if _, err := s.versions.PutVersion(t.Context(), s.vault, ocr, params); err != nil {
		t.Fatal(err)
	}
}

func TestAPartialTextStaysOnTheDeviceUntilItIsWhole(t *testing.T) {
	t.Parallel()
	s := newScene(t)
	s.recordScan(t)
	pages := []domain.TextSegment{{Text: "one "}, {Text: "two"}}
	s.put(t, plugin.TextPut{IsPartial: true, Segments: pages[:1]})
	if files := s.stores.ListFiles(t); len(files) != 1 || !strings.HasSuffix(files[0], textdomain.PartialExtension) {
		t.Errorf("the files are %v, want one partial text", files)
	}

	s.put(t, plugin.TextPut{KeptSegmentCount: 1, Segments: pages[1:]})

	if _, words := s.getLiveVersion(t); words != "one two" {
		t.Errorf("the whole text is %q", words)
	}
	if files := s.stores.ListFiles(t); len(files) != 1 || strings.HasSuffix(files[0], textdomain.PartialExtension) {
		t.Errorf("the files are %v, want the whole text alone", files)
	}

	s.put(t, plugin.TextPut{IsPartial: true, Segments: pages[:1]})
	if _, words := s.getLiveVersion(t); words != "one two" {
		t.Errorf("a new partial text replaced the whole one with %q", words)
	}
}

func TestRemoveDataDeletesEveryTextAndReportsTheVault(t *testing.T) {
	t.Parallel()
	s := newScene(t)
	s.recordScan(t)
	s.runEntry(t, ocr)
	damaged := s.stores.ListFiles(t)[0][:64] + textdomain.PartialExtension
	s.writeTextFile(t, damaged, []byte("not a text"))
	s.listener.take()
	reported := 0
	changes := textversion.NewChanges(s.versions.Texts, func(domain.VaultID) { reported++ })
	changes.SetListener(s.listener)
	data := textversion.NewTextData(s.versions.Texts, changes)

	if err := data.RemoveData(t.Context(), s.vault); err != nil {
		t.Fatal(err)
	}

	if files, records := s.stores.ListFiles(t), s.stores.ListRecords(t, ""); len(files) != 0 || len(records) != 0 {
		t.Errorf("the files %v and the records %+v are left", files, records)
	}
	if changed := s.listener.take(); reported != 1 || !slices.Equal(changed, []string{scanPath}) {
		t.Errorf("the vault was reported %d times and the files %v, want once and the scan", reported, changed)
	}
}
