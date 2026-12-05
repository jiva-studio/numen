package link

import (
	"context"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/plugins/tools-media-importer/backend/domain/address"
)

// pageExt ends the name of the page that frames the player of a link's video.
const pageExt = ".html"

// PlayerPages renders the page that frames the player at the address player for the link at the
// address link.
type PlayerPages interface {
	RenderPlayerPage(link, player string) ([]byte, error)
}

func writePage(ctx context.Context, pages PlayerPages, store host.StoreWriter, key string, link address.URL) (string, bool, error) {
	player, ok := address.GetPlayerURL(link)
	if !ok {
		return "", false, nil
	}
	page, err := pages.RenderPlayerPage(string(link), player)
	if err != nil {
		return "", false, err
	}
	name := key + pageExt
	return name, true, store.Write(ctx, name, page)
}
