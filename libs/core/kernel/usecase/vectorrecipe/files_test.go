package vectorrecipe_test

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/index"
	"github.com/jiva-studio/numen/libs/core/kernel/adapter/index/chunk"
	"github.com/jiva-studio/numen/libs/core/kernel/adapter/index/vectorfile"
	"github.com/jiva-studio/numen/libs/core/kernel/adapter/index/vectorlog"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/vector"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/derivedfile"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaulttest"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport/indexfile"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/vectorrecipe"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

type vaultList []domain.Vault

func (l vaultList) List() ([]domain.Vault, error) { return l, nil }

func getGarden() vector.Recipe {
	return vector.Recipe{Key: "small|int8@0.4", Name: "Small model@4", Width: 4}
}

// device is one device with its own index and copy of the vault, over the use cases of the files of vectors.
type device struct {
	db       *index.DB
	vault    domain.Vault
	clean    *vectorrecipe.CleanFiles
	states   *vectorlog.Repository
	write    *vectorrecipe.WriteFiles
	read     *vectorrecipe.ReadFiles
	imported *int
	skipped  *[]error
}

func openDevice(t *testing.T) device {
	t.Helper()
	db, err := index.Open(t.Context(), indexfile.GetPath(t), index.DisableSync())
	if err != nil {
		t.Fatal(err)
	}
	testsupport.CloseAfter(t, db)
	d := device{db: db, vault: vaulttest.NewVault(t, nil), states: db.Vaults().VectorFiles(), imported: new(int), skipped: &[]error{}}
	files, format := derivedfile.DataFiles{}, vectorfile.Codec{}
	lock := vectorrecipe.NewFilesLock(files)
	recipe := func() (vector.Recipe, bool) { return getGarden(), true }
	d.write = vectorrecipe.NewWriteFiles(vectorrecipe.WriteFilesDeps{
		Lock: lock, Files: files, Format: format, States: d.states, Vectors: d.states, Recipe: recipe,
		Clock: testsupport.NewClock(), Entropy: testsupport.GetMachineEntropy(), Report: func(domain.VaultID) {},
	})
	d.clean = vectorrecipe.NewCleanFiles(vectorrecipe.CleanFilesDeps{
		Lock: lock, Files: files, Format: format, States: d.states, Used: d.states, Recipe: recipe,
		Clock: testsupport.NewClock(), Entropy: testsupport.GetMachineEntropy(), Report: func(domain.VaultID) {},
	})
	d.read = vectorrecipe.NewReadFiles(vectorrecipe.ReadFilesDeps{
		Lock: lock, Files: files, Format: format, States: d.states, Vectors: d.states, Recipe: recipe,
		Report: func(domain.VaultID) { *d.imported++ },
	})
	return d
}

func (d device) receive(t *testing.T) {
	t.Helper()
	skipped, err := d.read.Execute(t.Context(), d.vault)
	if err != nil {
		t.Fatal(err)
	}
	*d.skipped = append(*d.skipped, skipped...)
}

func (d device) listFiles(t *testing.T) []string {
	t.Helper()
	files, err := derivedfile.DataFiles{}.List(t.Context(), d.vault, vector.FilesFolder)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, one := range files {
		if vector.IsFileName(one.Path) {
			names = append(names, one.Path)
		}
	}
	return names
}

func makeVectors(texts ...string) []vector.SharedVector {
	var out []vector.SharedVector
	for _, text := range texts {
		hash := sha256.Sum256([]byte(text))
		out = append(out, vector.SharedVector{Hash: hash[:], Value: hash[:getGarden().Width]})
	}
	return out
}

func putFile(t *testing.T, d device, name string, data []byte) {
	t.Helper()
	if err := (derivedfile.DataFiles{}).Write(t.Context(), d.vault, name, bytes.NewReader(data)); err != nil {
		t.Fatal(err)
	}
}

func TestReadFiles_ImportsTheVectorsOfAFileFromAnotherDevice(t *testing.T) {
	d := openDevice(t)
	data, err := vectorfile.Codec{}.AppendToFile(t.Context(), nil, vector.File{Recipe: getGarden(), Vectors: makeVectors("heat", "frost")})
	if err != nil {
		t.Fatal(err)
	}
	putFile(t, d, "embeddings/atlas.db", data)

	d.receive(t)
	d.receive(t)

	if *d.imported != 1 {
		t.Errorf("the vault was reported %d times, want once", *d.imported)
	}
	added, err := d.states.ImportVectors(t.Context(), getGarden(), makeVectors("heat", "frost"))
	if err != nil || added != 0 {
		t.Errorf("importing the same vectors added %d, %v; want none", added, err)
	}
	used, total, err := d.states.ListUsedHashes(t.Context(), d.vault.ID, "embeddings/atlas.db")
	if err != nil || len(used) != 0 || total != 2 {
		t.Errorf("the file holds %d in use of %d, %v; want 0 of 2 before the notes are here", len(used), total, err)
	}
}

func TestADamagedFileIsReportedOnceAndSkipped(t *testing.T) {
	d := openDevice(t)
	putFile(t, d, "embeddings/atlas.db", []byte("not a database"))

	d.receive(t)
	d.receive(t)

	if len(*d.skipped) != 1 {
		t.Errorf("reported %v, want one failure", *d.skipped)
	}
}

func TestTheFileOfARecipeThatIsDeletedIsRemoved(t *testing.T) {
	d := openDevice(t)
	data, err := vectorfile.Codec{}.AppendToFile(t.Context(), nil, vector.File{Recipe: getGarden(), Vectors: makeVectors("heat")})
	if err != nil {
		t.Fatal(err)
	}
	putFile(t, d, "embeddings/atlas.db", data)
	d.receive(t)
	files := derivedfile.DataFiles{}
	deletion := vectorrecipe.NewDeleteVectorRecipe(newRecipes()).WithFiles(vectorrecipe.DeleteVectorRecipeDeps{
		Vaults: vaultList{d.vault}, Lock: vectorrecipe.NewFilesLock(files), Files: files,
		Format: vectorfile.Codec{}, States: d.states, Report: func(domain.VaultID) {},
	})

	if err := deletion.Execute(t.Context(), getGarden().Key); err != nil {
		t.Fatal(err)
	}

	if got := d.listFiles(t); len(got) != 0 {
		t.Errorf("the files %v are left, want none", got)
	}
}

func saveBook(t *testing.T, d device, texts ...string) []vector.SharedVector {
	t.Helper()
	if err := d.db.Vaults().Repository().Register(t.Context(), d.vault.ID); err != nil {
		t.Fatal(err)
	}
	var small []domain.Chunk
	for i, text := range texts {
		small = append(small, domain.Chunk{Start: i * 50, Length: 50, Text: text})
	}
	if err := d.db.Chunks().Sources().SaveExtraction(t.Context(), d.vault.ID, domain.SourceChunks{
		Source: domain.Source{
			FileStat:    domain.FileStat{Path: "atlas.epub", Kind: domain.KindFile, Size: 100, ModTime: time.Unix(1, 0)},
			ContentHash: "atlas",
			Recipe:      "epub",
		},
		Chunks: []domain.Chunk{{Start: 0, Length: 50 * len(texts), Text: strings.Join(texts, " "), Small: small}},
	}); err != nil {
		t.Fatal(err)
	}
	records, err := d.db.Chunks().Vectors().GetUnembeddedChunks(t.Context(), d.vault.ID, getGarden().Key, chunk.Cursor{}, 100)
	if err != nil {
		t.Fatal(err)
	}
	var made []vector.SharedVector
	for _, one := range records {
		hash, err := hex.DecodeString(one.ChunkHash)
		if err != nil {
			t.Fatal(err)
		}
		made = append(made, vector.SharedVector{Hash: hash, Value: hash[:getGarden().Width]})
	}
	if _, err := d.states.ImportVectors(t.Context(), getGarden(), made); err != nil {
		t.Fatal(err)
	}
	return made
}

func (d device) flush(t *testing.T) {
	t.Helper()
	if err := d.write.Execute(t.Context(), d.vault); err != nil {
		t.Fatal(err)
	}
}

func TestTheVectorsADeviceMadeReachAnotherDeviceThroughAFile(t *testing.T) {
	computer, phone := openDevice(t), openDevice(t)
	made := saveBook(t, computer, "heat flows", "frost falls")

	computer.flush(t)
	computer.flush(t)

	names := computer.listFiles(t)
	if len(made) != 2 || len(names) != 1 {
		t.Fatalf("%d vectors are in the files %v, want 2 in one file", len(made), names)
	}
	data, err := os.ReadFile(filepath.Join(computer.vault.Path, ".numen", names[0]))
	if err != nil {
		t.Fatal(err)
	}
	putFile(t, phone, names[0], data)
	phone.receive(t)

	added, err := phone.states.ImportVectors(t.Context(), getGarden(), made)
	if err != nil || added != 0 || *phone.imported != 1 {
		t.Errorf("the phone lacked %d vectors after reading, %v", added, err)
	}
}

func TestCleanFiles_RemovesTheFileOfRemovedTexts(t *testing.T) {
	d := openDevice(t)
	saveBook(t, d, "heat flows", "frost falls")
	d.flush(t)
	written := d.listFiles(t)

	saveBook(t, d, "stone rests")
	if err := d.clean.Execute(t.Context(), d.vault); err != nil {
		t.Fatal(err)
	}

	for _, name := range d.listFiles(t) {
		if slices.Contains(written, name) {
			t.Errorf("the file %s of texts that are gone is left", name)
		}
	}
}

func TestRemoveData_DeletesTheFilesOfAVault(t *testing.T) {
	d := openDevice(t)
	saveBook(t, d, "heat flows")
	d.flush(t)
	files := derivedfile.DataFiles{}
	deletion := vectorrecipe.NewDeleteVaultFiles(vectorrecipe.NewFilesLock(files), files, d.states, func(domain.VaultID) {})

	if err := deletion.RemoveData(t.Context(), d.vault); err != nil {
		t.Fatal(err)
	}

	if got := d.listFiles(t); len(got) != 0 {
		t.Errorf("the files %v are left, want none", got)
	}
}
