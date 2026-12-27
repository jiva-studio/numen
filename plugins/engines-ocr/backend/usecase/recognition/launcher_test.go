package recognition_test

import (
	"context"
	"errors"
	"image"
	"strings"
	"sync"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/hosttest"
	"github.com/jiva-studio/numen/plugins/engines-ocr/backend/domain/scan"
	"github.com/jiva-studio/numen/plugins/engines-ocr/backend/internal/adapter/progressjson"
	"github.com/jiva-studio/numen/plugins/engines-ocr/backend/ports"
	"github.com/jiva-studio/numen/plugins/engines-ocr/backend/usecase/recognition"
)

type stubDoc struct {
	pageCount int
}

func (d stubDoc) GetPageCount() int  { return d.pageCount }
func (d stubDoc) HasTextLayer() bool { return false }
func (d stubDoc) RenderPage(int, int) (image.Image, error) {
	return image.NewRGBA(image.Rect(0, 0, 100, 100)), nil
}
func (d stubDoc) Close() error { return nil }

type stubDocs struct{}

func (stubDocs) Prepare(func(error)) {}
func (stubDocs) Open(string, []byte) (recognition.Document, error) {
	return stubDoc{pageCount: 1}, nil
}

type blockingRecognizer struct {
	started chan struct{}
	release chan struct{}
	once    sync.Once
}

func newBlockingRecognizer() *blockingRecognizer {
	return &blockingRecognizer{
		started: make(chan struct{}),
		release: make(chan struct{}),
	}
}

func (b *blockingRecognizer) Close() error { return nil }

func (b *blockingRecognizer) GetRecognitionModel() scan.Model {
	return scan.Model{Layout: "layout", Recognizer: "lines", DPI: 72, From: "test"}
}

func (b *blockingRecognizer) Recognize(ctx context.Context, _ image.Image) ([]scan.Block, error) {
	b.once.Do(func() { close(b.started) })
	select {
	case <-b.release:
		return []scan.Block{{Label: "text", Text: "recognized text"}}, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

type stubTexts struct {
	host.TextVersions
	listing host.TextVersionList
	listErr error
}

func (s stubTexts) ListVersions(context.Context, string) (host.TextVersionList, error) {
	if s.listErr != nil {
		return host.TextVersionList{}, s.listErr
	}
	return s.listing, nil
}

type stubFiles struct {
	recognition.Files
	vaultErr error
	statErr  error
}

func (s stubFiles) GetVault(ctx context.Context) (domain.Vault, error) {
	if s.vaultErr != nil {
		return domain.Vault{}, s.vaultErr
	}
	return s.Files.GetVault(ctx)
}

func (s stubFiles) StatFile(ctx context.Context, path string) (domain.FileStat, error) {
	if s.statErr != nil {
		return domain.FileStat{}, s.statErr
	}
	return s.Files.StatFile(ctx, path)
}

func TestFindLiveDerivedVersion(t *testing.T) {
	vault := hosttest.New("Physics")
	recVer := domain.TextVersion{
		Path:     "books/scan.pdf",
		PluginID: pluginID,
		Key:      recognition.VersionKey,
	}
	derivedVer := domain.TextVersion{
		Path:     "books/scan.pdf",
		PluginID: "md.numen.other",
		Key:      "cleaned",
		Source:   recVer.GetID(),
	}
	otherVer := domain.TextVersion{
		Path:     "books/scan.pdf",
		PluginID: "md.numen.other",
		Key:      "other",
	}
	cycleA := domain.TextVersion{
		Path:     "books/scan.pdf",
		PluginID: "md.numen.other",
		Key:      "a",
	}
	cycleB := domain.TextVersion{
		Path:     "books/scan.pdf",
		PluginID: "md.numen.other",
		Key:      "b",
		Source:   cycleA.GetID(),
	}
	cycleA.Source = cycleB.GetID()

	cases := []struct {
		name      string
		listing   host.TextVersionList
		listErr   error
		wantFound bool
		wantID    domain.TextVersionID
		wantErr   bool
	}{
		{
			name:    "list error",
			listErr: errors.New("texts unavailable"),
			wantErr: true,
		},
		{
			name:      "no live version",
			listing:   host.TextVersionList{Versions: []domain.TextVersion{recVer}},
			wantFound: false,
		},
		{
			name:      "direct live recognition",
			listing:   host.TextVersionList{Live: recVer.GetID(), Versions: []domain.TextVersion{recVer}},
			wantFound: true,
			wantID:    recVer.GetID(),
		},
		{
			name:      "derived live version",
			listing:   host.TextVersionList{Live: derivedVer.GetID(), Versions: []domain.TextVersion{recVer, derivedVer}},
			wantFound: true,
			wantID:    derivedVer.GetID(),
		},
		{
			name:      "unrelated live version",
			listing:   host.TextVersionList{Live: otherVer.GetID(), Versions: []domain.TextVersion{otherVer}},
			wantFound: false,
		},
		{
			name:      "cyclic source chain terminates",
			listing:   host.TextVersionList{Live: cycleA.GetID(), Versions: []domain.TextVersion{cycleA, cycleB}},
			wantFound: false,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec, err := recognition.New(recognition.Host{Records: progressjson.Codec{},
				GetVault: func(id domain.VaultID) recognition.Files { return vault.With(id) },
				Store:    func(id domain.VaultID) recognition.Folder { return vault.Store().With(id) },
				GetTexts: func(id domain.VaultID) host.TextVersions {
					return stubTexts{TextVersions: hosttest.NewTexts("Physics", pluginID).With(id), listing: tc.listing, listErr: tc.listErr}
				},
				Queue:     hosttest.NewQueue(),
				Documents: stubDocs{},
			}, func(context.Context) (ports.Recognizer, error) {
				return &pages{says: "ok"}, nil
			})
			if err != nil {
				t.Fatal(err)
			}
			got, found, err := rec.FindLiveDerivedVersion(t.Context(), "Physics", "books/scan.pdf", pluginID)
			if tc.wantErr {
				if err == nil {
					t.Fatal("expected error, got nil")
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if found != tc.wantFound {
				t.Fatalf("found = %v, want %v", found, tc.wantFound)
			}
			if found && got.GetID() != tc.wantID {
				t.Fatalf("version ID = %q, want %q", got.GetID(), tc.wantID)
			}
		})
	}
}

func TestLauncherCreateValidationAndStates(t *testing.T) {
	vault := hosttest.New("Physics")
	vault.WriteFile("books/scan.pdf", "fake pdf")
	blocker := newBlockingRecognizer()

	rec, err := recognition.New(recognition.Host{Records: progressjson.Codec{},
		GetVault:  func(id domain.VaultID) recognition.Files { return vault.With(id) },
		Store:     func(id domain.VaultID) recognition.Folder { return vault.Store().With(id) },
		GetTexts:  func(id domain.VaultID) host.TextVersions { return hosttest.NewTexts("Physics", pluginID).With(id) },
		Queue:     hosttest.NewQueue(),
		Documents: stubDocs{},
	}, func(context.Context) (ports.Recognizer, error) {
		return blocker, nil
	})
	if err != nil {
		t.Fatal(err)
	}

	launcher := recognition.NewLauncher(rec, pluginID, ignoreRunEnd)
	defer launcher.Close()

	if _, err := launcher.Create(t.Context(), "", "books/scan.pdf"); err == nil {
		t.Fatal("Create with empty vault succeeded")
	}
	if _, err := launcher.Create(t.Context(), "Physics", ""); err == nil {
		t.Fatal("Create with empty path succeeded")
	}
	if _, err := launcher.Create(t.Context(), "Physics", "books/missing.pdf"); err == nil || !strings.Contains(err.Error(), "not found") {
		t.Fatalf("Create missing file = %v, want not found error", err)
	}

	shown, err := launcher.GetShownVaultID(t.Context())
	if err != nil || shown != "Physics" {
		t.Fatalf("GetShownVaultID = %q, %v; want Physics", shown, err)
	}

	out, err := launcher.Create(t.Context(), "Physics", "books/scan.pdf")
	if err != nil || out.State != recognition.StateStarted || out.Path != "books/scan.pdf" {
		t.Fatalf("Create = %+v, %v; want StateStarted", out, err)
	}
	<-blocker.started

	running, err := launcher.IsRunning(t.Context(), "Physics", "books/scan.pdf")
	if err != nil || !running {
		t.Fatalf("IsRunning = %v, %v; want true", running, err)
	}

	out2, err := launcher.Create(t.Context(), "Physics", "books/scan.pdf")
	if err != nil || out2.State != recognition.StateRunning {
		t.Fatalf("second Create while running = %+v, %v; want StateRunning", out2, err)
	}

	if err := launcher.StartFile(t.Context(), "books/scan.pdf"); !errors.Is(err, recognition.ErrAlreadyRecognizing) {
		t.Fatalf("StartFile while running = %v, want ErrAlreadyRecognizing", err)
	}

	close(blocker.release)
	launcher.Close()

	// After Close, starting a new recognition fails.
	if _, err := launcher.CreateInBackground(t.Context(), "Physics", "books/scan.pdf"); err == nil {
		t.Fatal("CreateInBackground after Close succeeded")
	}
}

func TestLauncherCreateWithLiveVersion(t *testing.T) {
	vault := hosttest.New("Physics")
	vault.WriteFile("books/scan.pdf", "fake pdf")
	recVer := domain.TextVersion{
		Path:     "books/scan.pdf",
		PluginID: pluginID,
		Key:      recognition.VersionKey,
	}
	rec, err := recognition.New(recognition.Host{Records: progressjson.Codec{},
		GetVault: func(id domain.VaultID) recognition.Files { return vault.With(id) },
		Store:    func(id domain.VaultID) recognition.Folder { return vault.Store().With(id) },
		GetTexts: func(id domain.VaultID) host.TextVersions {
			return stubTexts{
				TextVersions: hosttest.NewTexts("Physics", pluginID).With(id),
				listing:      host.TextVersionList{Live: recVer.GetID(), Versions: []domain.TextVersion{recVer}},
			}
		},
		Queue:     hosttest.NewQueue(),
		Documents: stubDocs{},
	}, func(context.Context) (ports.Recognizer, error) {
		return &pages{says: "ok"}, nil
	})
	if err != nil {
		t.Fatal(err)
	}

	launcher := recognition.NewLauncher(rec, pluginID, ignoreRunEnd)
	defer launcher.Close()

	out, err := launcher.CreateInBackground(t.Context(), "Physics", "books/scan.pdf")
	if err != nil || out.State != recognition.StateDone || out.Version != string(recVer.GetID()) {
		t.Fatalf("CreateInBackground = %+v, %v; want StateDone with version %q", out, err, recVer.GetID())
	}
}

func TestLauncherErrorPathsAndStartFile(t *testing.T) {
	vault := hosttest.New("Physics")
	vault.WriteFile("books/scan.pdf", "fake pdf")

	t.Run("stat non-NotExist error", func(t *testing.T) {
		statBoom := errors.New("io error")
		rec, err := recognition.New(recognition.Host{Records: progressjson.Codec{},
			GetVault:  func(id domain.VaultID) recognition.Files { return stubFiles{Files: vault.With(id), statErr: statBoom} },
			Store:     func(id domain.VaultID) recognition.Folder { return vault.Store().With(id) },
			GetTexts:  func(id domain.VaultID) host.TextVersions { return hosttest.NewTexts("Physics", pluginID).With(id) },
			Queue:     hosttest.NewQueue(),
			Documents: stubDocs{},
		}, func(context.Context) (ports.Recognizer, error) { return &pages{says: "ok"}, nil })
		if err != nil {
			t.Fatal(err)
		}
		launcher := recognition.NewLauncher(rec, pluginID, ignoreRunEnd)
		defer launcher.Close()

		if _, err := launcher.Create(t.Context(), "Physics", "books/scan.pdf"); !errors.Is(err, statBoom) {
			t.Fatalf("Create = %v, want %v", err, statBoom)
		}
		if err := launcher.StartFile(t.Context(), "books/scan.pdf"); !errors.Is(err, statBoom) {
			t.Fatalf("StartFile = %v, want %v", err, statBoom)
		}
	})

	t.Run("FindLiveDerivedVersion error", func(t *testing.T) {
		listBoom := errors.New("list failed")
		rec, err := recognition.New(recognition.Host{Records: progressjson.Codec{},
			GetVault: func(id domain.VaultID) recognition.Files { return vault.With(id) },
			Store:    func(id domain.VaultID) recognition.Folder { return vault.Store().With(id) },
			GetTexts: func(id domain.VaultID) host.TextVersions {
				return stubTexts{TextVersions: hosttest.NewTexts("Physics", pluginID).With(id), listErr: listBoom}
			},
			Queue:     hosttest.NewQueue(),
			Documents: stubDocs{},
		}, func(context.Context) (ports.Recognizer, error) { return &pages{says: "ok"}, nil })
		if err != nil {
			t.Fatal(err)
		}
		launcher := recognition.NewLauncher(rec, pluginID, ignoreRunEnd)
		defer launcher.Close()

		if _, err := launcher.Create(t.Context(), "Physics", "books/scan.pdf"); !errors.Is(err, listBoom) {
			t.Fatalf("Create = %v, want %v", err, listBoom)
		}
	})

	t.Run("GetVaultID error in StartFile", func(t *testing.T) {
		vaultBoom := errors.New("no shown vault")
		rec, err := recognition.New(recognition.Host{Records: progressjson.Codec{},
			GetVault: func(id domain.VaultID) recognition.Files {
				return stubFiles{Files: vault.With(id), vaultErr: vaultBoom}
			},
			Store:     func(id domain.VaultID) recognition.Folder { return vault.Store().With(id) },
			GetTexts:  func(id domain.VaultID) host.TextVersions { return hosttest.NewTexts("Physics", pluginID).With(id) },
			Queue:     hosttest.NewQueue(),
			Documents: stubDocs{},
		}, func(context.Context) (ports.Recognizer, error) { return &pages{says: "ok"}, nil })
		if err != nil {
			t.Fatal(err)
		}
		launcher := recognition.NewLauncher(rec, pluginID, ignoreRunEnd)
		defer launcher.Close()

		if err := launcher.StartFile(t.Context(), "books/scan.pdf"); !errors.Is(err, vaultBoom) {
			t.Fatalf("StartFile = %v, want %v", err, vaultBoom)
		}
	})

	t.Run("StartFile succeeds and Close cancels in-flight run", func(t *testing.T) {
		blocker := newBlockingRecognizer()
		rec, err := recognition.New(recognition.Host{Records: progressjson.Codec{},
			GetVault:  func(id domain.VaultID) recognition.Files { return vault.With(id) },
			Store:     func(id domain.VaultID) recognition.Folder { return vault.Store().With(id) },
			GetTexts:  func(id domain.VaultID) host.TextVersions { return hosttest.NewTexts("Physics", pluginID).With(id) },
			Queue:     hosttest.NewQueue(),
			Documents: stubDocs{},
		}, func(context.Context) (ports.Recognizer, error) { return blocker, nil })
		if err != nil {
			t.Fatal(err)
		}
		launcher := recognition.NewLauncher(rec, pluginID, ignoreRunEnd)

		if err := launcher.StartFile(t.Context(), "books/scan.pdf"); err != nil {
			t.Fatalf("StartFile = %v, want nil", err)
		}
		<-blocker.started
		// Close cancels the in-flight run and waits for it to finish.
		launcher.Close()

		if err := launcher.StartFile(t.Context(), "books/scan.pdf"); err == nil {
			t.Fatal("StartFile after Close succeeded")
		}
	})

	t.Run("Cancel stops a single in-flight run", func(t *testing.T) {
		blocker := newBlockingRecognizer()
		rec, err := recognition.New(recognition.Host{Records: progressjson.Codec{},
			GetVault:  func(id domain.VaultID) recognition.Files { return vault.With(id) },
			Store:     func(id domain.VaultID) recognition.Folder { return vault.Store().With(id) },
			GetTexts:  func(id domain.VaultID) host.TextVersions { return hosttest.NewTexts("Physics", pluginID).With(id) },
			Queue:     hosttest.NewQueue(),
			Documents: stubDocs{},
		}, func(context.Context) (ports.Recognizer, error) { return blocker, nil })
		if err != nil {
			t.Fatal(err)
		}
		launcher := recognition.NewLauncher(rec, pluginID, ignoreRunEnd)
		defer launcher.Close()

		if err := launcher.StartFile(t.Context(), "books/scan.pdf"); err != nil {
			t.Fatalf("StartFile = %v, want nil", err)
		}
		<-blocker.started
		launcher.Cancel("Physics", "books/other.pdf")
		launcher.Cancel("Physics", "books/scan.pdf")
		launcher.Close()
	})
}

func ignoreRunEnd(context.Context, domain.VaultID, string) {}
