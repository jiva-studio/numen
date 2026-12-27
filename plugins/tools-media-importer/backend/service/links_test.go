package service

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/plugins/tools-media-importer/backend/api"
)

func TestCreateLinksMakesANoteOfEachWebAddressInTheFolder(t *testing.T) {
	s := newMockFixture(t)
	service := linkServer{links: s.links}

	created, err := service.createLinks(t.Context(), api.CreateLinksRequest{
		Folder: "talks", URLs: []string{"not an address", videoAddress},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(created.Paths) != 1 || len(created.Failed) != 0 || !strings.HasPrefix(created.Paths[0], "talks/") {
		t.Fatalf("created %+v, want one note in talks", created)
	}
	path := created.Paths[0]
	s.queue.WaitForEnd(t, "text:Mills:"+path)
	s.queue.WaitForEnd(t, "copy:Mills:"+path)

	if found, err := service.getLink(t.Context(), api.GetLinkRequest{Path: path}); err != nil || found != (api.GetLinkResponse{URL: videoAddress, IsCopyable: true}) {
		t.Errorf("the note created reads %+v (%v)", found, err)
	}
	if raw, _ := s.mills.Vault.ReadContent(path); !strings.Contains(raw, "page: plugin://"+PluginID+"/") || !strings.Contains(raw, "media: plugin://"+PluginID+"/") {
		t.Errorf("the note created is %s, want its page and media", raw)
	}
}

func TestCreateLinksNamesTheAddressesThatFailed(t *testing.T) {
	s := newMockFixture(t)
	s.mills.Vault.SetError("ListPathsOfType", errors.New("the index is away"))

	created, err := linkServer{links: s.links}.createLinks(t.Context(), api.CreateLinksRequest{URLs: []string{videoAddress}})

	if err != nil || len(created.Paths) != 0 || !slices.Equal(created.Failed, []string{videoAddress}) {
		t.Errorf("createLinks = %+v (%v), want %s failed", created, err, videoAddress)
	}
}
