package service

import (
	"strings"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/clock/clocktest"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/command"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/tools"
	"github.com/jiva-studio/numen/plugins/tools-media-importer/backend/domain/fetch"
	"github.com/jiva-studio/numen/plugins/tools-media-importer/backend/internal/adapter/random"
	"github.com/jiva-studio/numen/plugins/tools-media-importer/backend/internal/adapter/webpage"
	"github.com/jiva-studio/numen/plugins/tools-media-importer/backend/internal/testsupport"
	"github.com/jiva-studio/numen/plugins/tools-media-importer/backend/ports"
	"github.com/jiva-studio/numen/plugins/tools-media-importer/backend/testsupport/downloadtest"
	"github.com/jiva-studio/numen/plugins/tools-media-importer/backend/usecase/link"
)

// videoAddress is an address the mock downloader takes for a video site.
const videoAddress = "https://www.youtube.com/watch?v=tidalmill01"

// fixture is the plugin over the vault Mills, which the host shows, and the vault Chemistry.
type fixture struct {
	mills     *testsupport.Space
	chemistry *testsupport.Space
	queue     *testsupport.Queue
	hosted    link.Host
	work      *link.Background
	links     useCases
	commands  *command.Registry
	registry  *tools.Registry
}

func newFixture(t *testing.T, fetcher ports.Fetcher) *fixture {
	t.Helper()
	s := &fixture{
		mills: testsupport.NewSpace("Mills", PluginID), chemistry: testsupport.NewSpace("Chemistry", PluginID),
		queue: testsupport.NewQueue(),
	}
	spaces := testsupport.NewSpaces(s.mills, s.chemistry)
	source := new(clocktest.Fake)
	source.Set(time.Unix(1_700_000_000, 0))
	s.hosted = link.Host{
		PluginID: PluginID,
		GetVault: func(id domain.VaultID) link.Vault {
			space := spaces.Get(id)
			return link.Vault{Files: space.Vault, Writer: space.Vault, Feed: space.Feed}
		},
		Store: func(id domain.VaultID) link.Folder {
			space := spaces.Get(id)
			return link.Folder{Files: space.Folder, Writer: space.Folder}
		},
		GetTexts: func(id domain.VaultID) link.Texts { return spaces.Get(id).Texts },
		Queue:    s.queue, Clock: source, Entropy: random.Entropy{},
	}
	s.work = link.NewBackground(s.hosted)
	t.Cleanup(s.work.Close)
	s.links = newUseCases(s.hosted, s.work,
		func() ports.Fetcher { return fetcher },
		func() fetch.Settings { return fetch.Settings{IsAutomatic: true, IsTextDownloadAutomatic: true} })
	var err error
	if s.commands, err = newCommands(s.links); err != nil {
		t.Fatal(err)
	}
	if s.registry, err = NewTools(s.links.importer).BuildRegistry(); err != nil {
		t.Fatal(err)
	}
	return s
}

func newMockFixture(t *testing.T) *fixture {
	t.Helper()
	return newFixture(t, downloadtest.NewMock(webpage.New()))
}

// listCopies returns the names of the copies the folder has.
func listCopies(t *testing.T, folder *testsupport.Folder) []string {
	t.Helper()
	files, err := folder.List(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, one := range files {
		if strings.HasSuffix(one.Name, ".wav") {
			names = append(names, one.Name)
		}
	}
	return names
}

func (s *fixture) runImport(t *testing.T, address string) command.Result {
	t.Helper()
	answer, err := s.commands.RunCommand(t.Context(), command.Request{
		Command: commandImport, Arguments: command.Arguments{argumentAddress: address},
	})
	if err != nil {
		t.Fatalf("Import link of %s failed: %v", address, err)
	}
	return answer
}
