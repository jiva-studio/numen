package file_test

import (
	"testing"
	"time"

	"connectrpc.com/connect"

	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/index"
	indexnote "github.com/jiva-studio/numen/libs/core/kernel/adapter/index/note"
	filewindow "github.com/jiva-studio/numen/libs/core/kernel/adapter/window/editor/file"
	pluginentries "github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	vaultdomain "github.com/jiva-studio/numen/libs/core/kernel/domain/vault"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultreader"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaulttest"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport/indexfile"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/file"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/vaultabsent"
)

const syncPlugin = "md.numen.tools.sync"

// listWithAbsentFile lists the root of a vault that holds a note and a file the sync plugin keeps in the cloud, while
// the plugin can fill files as isServed says.
func listWithAbsentFile(t *testing.T, isServed func(provider string) bool) map[string]*v1.Entry {
	t.Helper()
	v := vaulttest.NewVault(t, map[string]string{"Some name.md": "# Some name\n"})
	db, err := index.Open(t.Context(), indexfile.GetPath(t), index.DisableSync())
	if err != nil {
		t.Fatal(err)
	}
	testsupport.CloseAfter(t, db)
	kept := vaultdomain.AbsentFile{
		Path: "Numen Sync identity data.json", Size: 2048, Mtime: time.Date(2026, time.December, 1, 9, 0, 0, 0, time.UTC),
		Hash: "ab12", Provider: syncPlugin,
	}
	if err := db.AbsentFiles().PutAbsentFiles(t.Context(), v, []vaultdomain.AbsentFile{kept}); err != nil {
		t.Fatal(err)
	}
	readers := vaultabsent.NewReaders(vaultreader.Readers{}, db.AbsentFiles())
	choose := pluginentries.NewTabKindChoice(tabKinds{}.ListTabKinds, notesOnly{}.GetContentType, nil)
	handler := filewindow.NewHandler(
		filewindow.NewFolders(
			window{vault: v},
			file.NewListFolder(file.NewGetFolderEntries(readers, nil), indexnote.NewTabKinds(nil, choose)).WithServing(isServed),
			file.NewListFileKinds(file.NewGetFileKinds(readers, nil), choose), nil,
		),
		filewindow.NewChanges(window{vault: v}, window{vault: v}, nil, nil, nil, nil),
		nil, nil,
	)

	answer, err := handler.ListFiles(t.Context(), connect.NewRequest(&v1.ListFilesRequest{}))
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]*v1.Entry{}
	for _, one := range answer.Msg.GetEntries() {
		got[one.GetPath()] = one
	}
	return got
}

func TestAFileKeptByAProviderThatCanServeIsListedAsAbsentWithItsProvider(t *testing.T) {
	got := listWithAbsentFile(t, func(provider string) bool { return provider == syncPlugin })

	entry := got["Numen Sync identity data.json"]
	if entry == nil || !entry.GetIsAbsent() || entry.GetProvider() != syncPlugin {
		t.Errorf("the file is listed as %v, want absent and provided by %s", entry, syncPlugin)
	}
}

func TestAFileKeptByAProviderThatCannotServeIsListedWithNoAbsentMarkAndNoProvider(t *testing.T) {
	got := listWithAbsentFile(t, func(string) bool { return false })

	entry := got["Numen Sync identity data.json"]
	if entry == nil {
		t.Fatal("the file is not listed")
	}
	if entry.GetIsAbsent() || entry.GetProvider() != "" {
		t.Errorf("the file is absent = %v with provider %q, want neither", entry.GetIsAbsent(), entry.GetProvider())
	}
}

func TestAFileThatIsOnTheDeviceIsListedTheSameWhereTheProviderCannotServe(t *testing.T) {
	got := listWithAbsentFile(t, func(string) bool { return false })

	if entry := got["Some name.md"]; entry == nil || entry.GetIsAbsent() || entry.GetIsFolder() {
		t.Errorf("the note is listed as %v, want a present note", entry)
	}
}
