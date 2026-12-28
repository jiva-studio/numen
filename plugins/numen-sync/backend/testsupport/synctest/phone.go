package synctest

import (
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/assembly/groups"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/internal/adapter/blobseal"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/internal/adapter/cloud"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/internal/adapter/syncformat"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/stacktest"
)

// NewPhone makes a computer that is a phone: it restores the identity of the words, joins the account, signs in
// and lists the files that are downloaded on tap instead of downloading them. The others are those of NewSecondComputer.
func NewPhone(t *testing.T, server *stacktest.Server, clock *stacktest.Clock, vault string, words []string, others ...*Computer) *Computer {
	t.Helper()
	phone := NewSecondComputer(t, server, clock, vault, words, others...)
	phone.LazyHeavy = true
	return phone
}

func (c *Computer) FetchDeps() groups.Fetch {
	return groups.Fetch{
		Stage: c.getDownloadFile(), Revisions: cloud.NewRevisions(c.Cloud), Format: cloud.RevisionFormat{},
		Openers: ports.Openers{Blobs: blobseal.New(), Metas: syncformat.New()}, Blobs: cloud.NewBlobs(c.Cloud.BlobAPI), Crypto: c.Account, Host: c.Host, State: c.State,
		Shares: c.ShareDeps().Reader, Identity: c.Account, Chain: c.Cloud,
	}
}

func (c *Computer) ListAbsent(t *testing.T, id domain.VaultID) []host.AbsentFile {
	t.Helper()
	files, err := c.Vaults.With(id).ListAbsentFiles(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	return files
}

func (c *Computer) IsAbsent(t *testing.T, id domain.VaultID, path string) bool {
	t.Helper()
	for _, one := range c.ListAbsent(t, id) {
		if one.Path == path {
			return true
		}
	}
	return false
}
