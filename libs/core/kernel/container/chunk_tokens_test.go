package container_test

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport/pluginhost"

	"github.com/jiva-studio/numen/libs/core/kernel/usecase/indexing"

	"connectrpc.com/connect"

	"github.com/jiva-studio/numen/libs/core/kernel/container"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/chunking"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaulttest"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapterlib/wire/wiretest"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport/sourcefake"
	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
	"github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1/numenv1connect"
)

const chunkEmbeddingPluginID = "md.numen.embeddings"

// chunkingPlugin is an embedding plugin that reports the chunk size in tokens it is given.
type chunkingPlugin struct {
	wiretest.PluginLifecycle
	numenv1connect.UnimplementedSearchSourceServiceHandler
	tokens atomic.Int32
}

func (*chunkingPlugin) Configure(
	_ context.Context, _ *connect.Request[v1.ConfigureRequest],
) (*connect.Response[v1.ConfigureResponse], error) {
	return connect.NewResponse(&v1.ConfigureResponse{}), nil
}

func (p *chunkingPlugin) DescribeSearchSource(
	context.Context, *connect.Request[v1.DescribeSearchSourceRequest],
) (*connect.Response[v1.DescribeSearchSourceResponse], error) {
	return connect.NewResponse(&v1.DescribeSearchSourceResponse{
		Name: "test-model", Recipe: "test|test-model|8|512|mean|", Width: 8, Concurrency: 1,
		ChunkTokens: p.tokens.Load(),
	}), nil
}

func (*chunkingPlugin) IndexTexts(
	_ context.Context, req *connect.Request[v1.IndexTextsRequest],
) (*connect.Response[v1.IndexTextsResponse], error) {
	vectors := make([]*v1.FloatVector, len(req.Msg.GetTexts()))
	for i := range vectors {
		vectors[i] = &v1.FloatVector{Values: []float32{1, 0, 0, 0, 0, 0, 0, 0}}
	}
	return connect.NewResponse(&v1.IndexTextsResponse{Vectors: vectors}), nil
}

func openChunkingConfig(t *testing.T, tokens int32) (container.TestInstallation, *pluginhost.Host, *chunkingPlugin) {
	t.Helper()
	reporter := &chunkingPlugin{}
	reporter.tokens.Store(tokens)
	mux := http.NewServeMux()
	mux.Handle(numenv1connect.NewPluginLifecycleServiceHandler(reporter))
	mux.Handle(numenv1connect.NewSearchSourceServiceHandler(reporter))
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	port := wiretest.GetPort(t, server)

	root := t.TempDir()
	dir := filepath.Join(root, "embeddings")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	text := `{"id": "` + chunkEmbeddingPluginID + `", "name": "Embeddings", "version": "1.0.0", "capabilities": ["search.source"],
		"targets": ["desktop.notes"], "backend": {"entrypoint": "bin/run"}}`
	if err := os.WriteFile(filepath.Join(dir, "manifest.json"), []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	host := pluginhost.New(t, testsupport.GetMachine(), "desktop.notes", root)
	if err := host.Management.Discovery.Discover(); err != nil {
		t.Fatal(err)
	}
	// Each start takes the next of the processes started here.
	processes := []*exec.Cmd{wiretest.StartSleepProcess(t), wiretest.StartSleepProcess(t), wiretest.StartSleepProcess(t), wiretest.StartSleepProcess(t)}
	launches := &atomic.Int32{}
	host.Supervision.Processes.SetLauncher(func(_ context.Context, _ manifest.DiscoveredPlugin, _ int, _ string) (*os.Process, io.ReadCloser, error) {
		next := int(launches.Add(1)) - 1
		if next >= len(processes) {
			return nil, nil, errors.New("no process is left to start")
		}
		return processes[next].Process, wiretest.GetReadyOutput(port), nil
	})
	return container.NewTestInstallation(container.Config{
		Paths: container.Paths{ServiceDir: ".numen"},
	}, container.AdaptTestPlugins(host.Management, host.Supervision)), host, reporter
}

func openEmbedder(t *testing.T, cfg container.TestInstallation) {
	t.Helper()
	embedder, closeEmbedder, err := cfg.Embedder(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if embedder == nil {
		t.Fatal("no embedder was opened")
	}
	t.Cleanup(func() { testsupport.Close(t, closerOf(closeEmbedder)) })
}

type closerOf func() error

func (c closerOf) Close() error { return c() }

func TestChunkLimitIsTheCharacterBoundOfTheChunkSizeInTheCell(t *testing.T) {
	t.Parallel()
	cfg := container.NewTestInstallation(container.Config{}, nil)

	if got := cfg.CutNotes().Sizes.Limit; got != chunking.DefaultLimit {
		t.Errorf("cut at %d characters with no size set, want the default %d", got, chunking.DefaultLimit)
	}
	container.GetChunkTokens(cfg.Resources).Set(512)
	if got := cfg.CutNotes().Sizes.Limit; got != chunking.GetCharacterBound(512) {
		t.Errorf("cut at %d characters with 512 tokens, want %d", got, chunking.GetCharacterBound(512))
	}
	container.GetChunkTokens(cfg.Resources).Set(0)
	if got := cfg.CutNotes().Sizes.Limit; got != chunking.DefaultLimit {
		t.Errorf("cut at %d characters with no size known, want the default %d", got, chunking.DefaultLimit)
	}
}

func TestEveryCopyOfAConfigChunksAtTheSizeSetThroughOneCopy(t *testing.T) {
	t.Parallel()
	cfg := container.NewTestInstallation(container.Config{}, nil)
	copied := cfg

	container.GetChunkTokens(cfg.Resources).Set(300)

	if got := copied.CutNotes().Sizes.Limit; got != 600 {
		t.Errorf("a copy of the configuration cuts at %d characters, want 600", got)
	}
}

func TestNotesAreChunkedAtTheSizeTheEmbeddingPluginReports(t *testing.T) {
	t.Parallel()
	cfg, _, _ := openChunkingConfig(t, 300)

	openEmbedder(t, cfg)

	if got := container.GetChunkTokens(cfg.Resources).Get(); got != 300 {
		t.Errorf("the cell holds %d tokens, want the 300 the plugin reports", got)
	}
	if got := cfg.CutNotes().Sizes.Limit; got != 600 {
		t.Errorf("notes are cut at %d characters, want 600", got)
	}
}

func TestAChangeOfTheChunkSizeOfThePluginReachesTheCell(t *testing.T) {
	t.Parallel()
	cfg, host, reporter := openChunkingConfig(t, 256)
	openEmbedder(t, cfg)

	reporter.tokens.Store(128)
	if err := updateSetting(t.Context(), host, chunkEmbeddingPluginID, "chunkTokens", 128); err != nil {
		t.Fatal(err)
	}

	wiretest.WaitUntil(t, "the cell to hold the new chunk size", func() bool { return container.GetChunkTokens(cfg.Resources).Get() == 128 })
}

func TestWithNoEmbeddingPluginNotesAreChunkedAtTheDefaultLimit(t *testing.T) {
	t.Parallel()
	cfg := container.NewTestInstallation(container.Config{}, nil)

	embedder, closeEmbedder, err := cfg.Embedder(t.Context())
	if err != nil || embedder != nil {
		t.Fatalf("Embedder = %v, %v; want none", embedder, err)
	}
	if err := closeEmbedder(); err != nil {
		t.Fatal(err)
	}
	if got := cfg.CutNotes().Sizes.Limit; got != chunking.DefaultLimit {
		t.Errorf("notes are cut at %d characters, want the default %d", got, chunking.DefaultLimit)
	}
	if container.GetChunkTokens(cfg.Resources).Get() != 0 {
		t.Errorf("the cell holds %d tokens with no plugin", container.GetChunkTokens(cfg.Resources).Get())
	}
}

func TestNoChunkSizeFromThePluginKeepsTheCellAtZero(t *testing.T) {
	t.Parallel()
	cfg, _, _ := openChunkingConfig(t, 0)

	openEmbedder(t, cfg)

	if got := container.GetChunkTokens(cfg.Resources).Get(); got != 0 {
		t.Errorf("the cell holds %d tokens, want 0", got)
	}
	if got := cfg.CutNotes().Sizes.Limit; got != chunking.DefaultLimit {
		t.Errorf("notes are cut at %d characters, want the default %d", got, chunking.DefaultLimit)
	}
}

// The file texts follow the number through the recipe they keep, which names the sizes.
func TestFileTextsAreChunkedAtTheLimitOfTheCell(t *testing.T) {
	t.Parallel()
	db := makeIndex(t)
	cfg := container.NewTestInstallation(container.Config{Paths: container.Paths{ServiceDir: ".numen"}}, nil)
	v := domain.Vault{ID: "v", Path: t.TempDir()}

	container.GetChunkTokens(cfg.Resources).Set(256)
	smallSizes := cfg.CutNotes().Sizes
	small, err := container.IndexTexts(cfg, db, v)
	if err != nil {
		t.Fatal(err)
	}
	container.GetChunkTokens(cfg.Resources).Set(512)
	largeSizes := cfg.CutNotes().Sizes
	large, err := container.IndexTexts(cfg, db, v)
	if err != nil {
		t.Fatal(err)
	}

	if smallSizes.Limit != 512 || largeSizes.Limit != 1024 {
		t.Errorf("notes are cut at %d and %d characters, want 512 and 1024", smallSizes.Limit, largeSizes.Limit)
	}
	if small.Recipe() != chunking.GetTextVersionRecipe(smallSizes) || large.Recipe() != chunking.GetTextVersionRecipe(largeSizes) {
		t.Errorf("file texts are cut by %q and %q, want the sizes of the notes", small.Recipe(), large.Recipe())
	}
}

func TestEverySiteThatChunksNotesUsesTheSizeThePluginReports(t *testing.T) {
	t.Parallel()
	cfg, _, _ := openChunkingConfig(t, 300)
	openEmbedder(t, cfg)
	db := makeIndex(t)
	v := vaulttest.NewVault(t, map[string]string{"Hedge.md": "# Hedge\n\nThe hedge along the lane is thick and tangled.\n"})
	const limit = 600

	scanSizes := container.Scan(cfg, db).Cut.Sizes
	if scanSizes.Limit != limit {
		t.Errorf("Scan cuts at %d characters, want %d", scanSizes.Limit, limit)
	}
	texts, err := container.IndexTexts(cfg, db, v)
	if err != nil {
		t.Fatal(err)
	}
	if want := chunking.GetTextVersionRecipe(scanSizes); texts.Recipe() != want {
		t.Errorf("IndexTexts cuts by %q, want %q", texts.Recipe(), want)
	}
	opener := container.VaultOpener(cfg, db)
	if got := opener.GetScan().Cut.Sizes.Limit; got != limit {
		t.Errorf("the scan of VaultOpenerWith cuts at %d characters, want %d", got, limit)
	}
	refresh, isRefresh := opener.GetRefresh().(indexing.Refresh)
	if !isRefresh {
		t.Fatalf("the opener refreshes through %T, want indexing.Refresh", opener.GetRefresh())
	}
	if got := refresh.Cut.Sizes.Limit; got != limit {
		t.Errorf("the refresh of VaultOpenerWith cuts at %d characters, want %d", got, limit)
	}
}

// UpdateIndex and ReadWholeVault hide the cut they make, so the recipe each one records says it.
func TestTheNotesUpdateIndexAndReadWholeVaultSaveAreRecordedAtTheSizeThePluginReports(t *testing.T) {
	t.Parallel()
	cfg, _, _ := openChunkingConfig(t, 300)
	openEmbedder(t, cfg)
	db := makeIndex(t)
	v := vaulttest.NewVault(t, map[string]string{
		"Hedge.md": "# Hedge\n\nThe hedge along the lane is thick and tangled.\n",
		"Gate.md":  "# Gate\n\nThe gate of the orchard sticks in wet weather.\n",
	})
	recipe := chunking.NewCutNotes(300).Recipe()
	if recipe == "" {
		t.Fatal("a cut has no recipe")
	}
	if err := db.Vaults().Repository().Register(t.Context(), v.ID); err != nil {
		t.Fatal(err)
	}

	if err := container.UpdateIndex(cfg, db)(t.Context(), v, []string{"Hedge.md"}); err != nil {
		t.Fatal(err)
	}
	read, err := container.ReadWholeVault(cfg, t.Context(), db, sourcefake.Wrap(unit{"model"}), v)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := read.Execute(t.Context(), v, indexing.ReadCallbacks{}); err != nil {
		t.Fatal(err)
	}

	other, err := db.Chunks().Sources().GetSourcesWithOtherRecipe(t.Context(), v.ID, domain.KindNote, []string{recipe}, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(other) != 0 {
		t.Errorf("%s were not recorded with the recipe of a cut at 300 tokens", strings.Join(other, ", "))
	}
}

func TestAScanChecksTheRecordedChunkingOnlyWhereTheSizeIsKnown(t *testing.T) {
	t.Parallel()
	db := makeIndex(t)
	cfg := container.NewTestInstallation(container.Config{}, nil)

	if scan := container.Scan(cfg, db); scan.ShouldRecut {
		t.Error("a scan with no chunk size known checks the recorded cut")
	}
	container.GetChunkTokens(cfg.Resources).Set(256)
	scan := container.Scan(cfg, db)
	if !scan.ShouldRecut {
		t.Error("a scan with a chunk size known does not check the recorded cut")
	}
}

func TestANewChunkSizeMakesTheNextScanReadTheNotesAgain(t *testing.T) {
	t.Parallel()
	db := makeIndex(t)
	cfg := container.NewTestInstallation(container.Config{}, nil)
	v := vaulttest.NewVault(t, map[string]string{
		"Hedge.md":   "# Hedge\n\nThe hedge along the lane is thick and tangled.\n",
		"Gate.md":    "# Gate\n\nThe gate of the orchard sticks in wet weather.\n",
		"Compost.md": "# Compost\n\nThe compost heap sits behind the shed.\n",
	})

	container.GetChunkTokens(cfg.Resources).Set(256)
	first, err := container.Scan(cfg, db).Execute(t.Context(), v)
	if err != nil || first.Indexed != 3 {
		t.Fatalf("first scan: %+v, %v", first, err)
	}
	container.GetChunkTokens(cfg.Resources).Set(512)
	second, err := container.Scan(cfg, db).Execute(t.Context(), v)
	if err != nil || second.Indexed != 3 {
		t.Errorf("scan after the chunk size changed indexed %d notes (%v), want 3", second.Indexed, err)
	}
	third, err := container.Scan(cfg, db).Execute(t.Context(), v)
	if err != nil || third.Indexed != 0 {
		t.Errorf("scan at the same chunk size indexed %d notes (%v), want none", third.Indexed, err)
	}
}

// TestHelperProcessIdles is the body of the child process a test starts in place of a plugin; it does nothing in a normal run.
func TestHelperProcessIdles(t *testing.T) { wiretest.RunIdleChild(t) }
