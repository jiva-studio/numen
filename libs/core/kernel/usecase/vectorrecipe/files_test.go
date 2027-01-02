package vectorrecipe_test

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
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

func saveVectorFile(t *testing.T, d device, name string, recipe vector.Recipe, texts ...string) {
	t.Helper()
	data, err := vectorfile.Codec{}.AppendToFile(t.Context(), nil, vector.File{Recipe: recipe, Vectors: makeVectors(texts...)})
	if err != nil {
		t.Fatal(err)
	}
	putFile(t, d, name, data)
}

func listFileStates(t *testing.T, d device) []vector.FileState {
	t.Helper()
	states, err := d.states.ListFiles(t.Context(), d.vault.ID)
	if err != nil {
		t.Fatal(err)
	}
	return states
}

func TestReadFilesReimportsChangesAndForgetsMissingFiles(t *testing.T) {
	d := openDevice(t)
	const name = "embeddings/atlas.db"
	saveVectorFile(t, d, name, getGarden(), "heat")
	epoch := testsupport.GetEpoch()
	if err := os.Chtimes(filepath.Join(d.vault.Path, ".numen", name), epoch, epoch); err != nil {
		t.Fatal(err)
	}
	d.receive(t)
	saveVectorFile(t, d, name, getGarden(), "heat", "frost")
	d.receive(t)
	if *d.imported != 2 || len(*d.skipped) != 0 {
		t.Fatalf("imports = %d, skipped = %v, want two imports", *d.imported, *d.skipped)
	}
	if err := (derivedfile.DataFiles{}).Remove(t.Context(), d.vault, name); err != nil {
		t.Fatal(err)
	}
	d.receive(t)
	if got := listFileStates(t, d); len(got) != 0 || *d.imported != 2 {
		t.Errorf("states = %v, imports = %d, want no states and two imports", got, *d.imported)
	}
}

func TestReadFilesReportsOnlyNewVectors(t *testing.T) {
	d := openDevice(t)
	saveVectorFile(t, d, "embeddings/atlas.db", getGarden(), "heat")
	d.receive(t)
	saveVectorFile(t, d, "embeddings/copy.db", getGarden(), "heat")
	d.receive(t)
	if got := listFileStates(t, d); len(got) != 2 || *d.imported != 1 {
		t.Errorf("states = %v, imports = %d, want two states and one import", got, *d.imported)
	}
}

func TestReadFilesChecksWidthForTheActiveRecipe(t *testing.T) {
	d := openDevice(t)
	other := getGarden()
	other.Key = "other"
	saveVectorFile(t, d, "embeddings/other.db", other, "heat")
	other.Key = getGarden().Key
	other.Width = 2
	data, err := vectorfile.Codec{}.AppendToFile(t.Context(), nil, vector.File{
		Recipe: other, Vectors: []vector.SharedVector{{Hash: makeVectors("frost")[0].Hash, Value: []byte{1, 2}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	putFile(t, d, "embeddings/short.db", data)
	d.receive(t)
	if *d.imported != 1 || len(*d.skipped) != 1 || !errors.Is((*d.skipped)[0], vector.ErrDamagedFile) {
		t.Errorf("imports = %d, skipped = %v, want one import and one damaged file", *d.imported, *d.skipped)
	}
}

func TestReadFilesSkipsOversizedFilesOnce(t *testing.T) {
	d := openDevice(t)
	putFile(t, d, "embeddings/atlas.db", make([]byte, 4*vector.FileSizeLimit+1))
	d.receive(t)
	d.receive(t)
	if len(*d.skipped) != 1 || !errors.Is((*d.skipped)[0], vector.ErrDamagedFile) || *d.imported != 0 {
		t.Errorf("skipped = %v, imports = %d, want one damaged file", *d.skipped, *d.imported)
	}
}

func TestDeleteRecipeUsesPriorStateForDamagedFiles(t *testing.T) {
	d := openDevice(t)
	const name = "embeddings/atlas.db"
	saveVectorFile(t, d, name, getGarden(), "heat")
	other := getGarden()
	other.Key = "other"
	saveVectorFile(t, d, "embeddings/other.db", other, "frost")
	d.receive(t)
	putFile(t, d, name, []byte("damaged"))
	files := derivedfile.DataFiles{}
	var reports []domain.VaultID
	deletion := vectorrecipe.NewDeleteVectorRecipe(newRecipes()).WithFiles(vectorrecipe.DeleteVectorRecipeDeps{
		Vaults: vaultList{d.vault}, Lock: vectorrecipe.NewFilesLock(files), Files: files,
		Format: vectorfile.Codec{}, States: d.states, Report: func(id domain.VaultID) { reports = append(reports, id) },
	})
	if err := deletion.Execute(t.Context(), getGarden().Key); err != nil {
		t.Fatal(err)
	}
	if got := d.listFiles(t); !slices.Equal(got, []string{"embeddings/other.db"}) {
		t.Errorf("files = %v, want other.db", got)
	}
	if got := listFileStates(t, d); len(got) != 1 || got[0].Recipe != other.Key {
		t.Errorf("states = %v, want the other recipe", got)
	}
	if !slices.Equal(reports, []domain.VaultID{d.vault.ID}) {
		t.Errorf("reports = %v, want the changed vault once", reports)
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

func TestCleanFilesRetainsHalfAndRewritesLessThanHalf(t *testing.T) {
	d := openDevice(t)
	saveBook(t, d, "heat flows", "frost falls", "stone rests", "rain falls")
	d.flush(t)
	before := listFileStates(t, d)
	if len(before) != 1 {
		t.Fatalf("states = %v, want one file", before)
	}
	saveBook(t, d, "heat flows", "frost falls")
	if err := d.clean.Execute(t.Context(), d.vault); err != nil {
		t.Fatal(err)
	}
	if got := d.listFiles(t); !slices.Equal(got, []string{before[0].Name}) {
		t.Fatalf("files at half usage = %v, want the original file", got)
	}
	saveBook(t, d, "heat flows")
	if err := d.clean.Execute(t.Context(), d.vault); err != nil {
		t.Fatal(err)
	}
	after := listFileStates(t, d)
	if len(after) != 1 || after[0].Name == before[0].Name || !after[0].IsOwn || !after[0].IsCurrent {
		t.Fatalf("states = %v, want one new current file", after)
	}
	used, total, err := d.states.ListUsedHashes(t.Context(), d.vault.ID, after[0].Name)
	if err != nil || len(used) != 1 || total != 1 {
		t.Errorf("used = %d of %d, %v, want one of one", len(used), total, err)
	}
}

func TestCleanFilesPreservesAnotherDevicesFile(t *testing.T) {
	d := openDevice(t)
	const name = "embeddings/atlas.db"
	saveVectorFile(t, d, name, getGarden(), "heat")
	d.receive(t)
	if err := d.clean.Execute(t.Context(), d.vault); err != nil {
		t.Fatal(err)
	}
	if got := d.listFiles(t); !slices.Equal(got, []string{name}) {
		t.Errorf("files = %v, want the imported file", got)
	}
}

func TestWriteFilesAppendsToTheCurrentFile(t *testing.T) {
	d := openDevice(t)
	saveBook(t, d, "heat flows")
	d.flush(t)
	before := listFileStates(t, d)
	if len(before) != 1 {
		t.Fatalf("states = %v, want one file", before)
	}
	saveBook(t, d, "heat flows", "frost falls")
	d.flush(t)
	after := listFileStates(t, d)
	if len(after) != 1 || after[0].Name != before[0].Name || !after[0].IsCurrent || !after[0].IsOwn {
		t.Fatalf("states = %v, want an expanded current file", after)
	}
	used, total, err := d.states.ListUsedHashes(t.Context(), d.vault.ID, after[0].Name)
	if err != nil || len(used) != 2 || total != 2 {
		t.Errorf("used = %d of %d, %v, want two of two", len(used), total, err)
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
