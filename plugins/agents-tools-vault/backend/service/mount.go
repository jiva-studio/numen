package service

import (
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/server"
)

// Mount registers the vault tools on s, working the vault through the host the core gave s. It asks the host nothing:
// the host knows the token of the plugin only once the plugin is mounted, so library_query reads the functions of the
// search language each time the host lists the tools.
func Mount(s *server.Server) error {
	endpoint, err := s.GetHostEndpoint()
	if err != nil {
		return err
	}
	return mount(s, host.NewHost(endpoint), host.NewTextClient(endpoint), host.NewSearchClient(endpoint), host.NewHelpClient(endpoint))
}

func mount(s *server.Server, client *host.Host, texts *host.TextClient, search *host.SearchClient, help *host.HelpClient) error {
	registry, err := New(createVaultGetter(client)).WithLibrary(createLibraryGetter(texts, search), host.SearchFunctions{}).
		WithFunctionLister(search.ListSearchFunctions).WithVaultList(client.Vaults).WithHelp(help).BuildRegistry()
	if err != nil {
		return err
	}
	registry.Mount(s)
	return nil
}

func createVaultGetter(client *host.Host) func(domain.VaultID) Vault {
	return func(id domain.VaultID) Vault {
		on := client.With(id)
		return Vault{
			Files: on.Files, Writer: on.Files, Index: on.Files, Notes: on.Notes, Links: on.Links,
			Arranger: on.Notes, RelatedNotes: on.Notes, Problems: on.Vaults, Editor: on.Links, Selector: on.Vaults,
		}
	}
}

func createLibraryGetter(texts *host.TextClient, search *host.SearchClient) func(domain.VaultID) Library {
	return func(id domain.VaultID) Library {
		on := texts.With(id)
		searchOn := search.With(id)
		return Library{Versions: on, Texts: on, Search: searchOn, Queries: searchOn}
	}
}
