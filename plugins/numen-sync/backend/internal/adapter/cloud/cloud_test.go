package cloud_test

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/shared/syncprotocol"
	syncv1 "github.com/jiva-studio/numen/libs/shared/syncprotocol/gen/numen/sync/v1"
	"github.com/jiva-studio/numen/libs/shared/syncprotocol/slowwatchtest"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/internal/adapter/cloud"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/ownstacktest"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/stacktest"
)

func newVaultID(t *testing.T) []byte {
	t.Helper()
	id := make([]byte, 16)
	if _, err := rand.Read(id); err != nil {
		t.Fatal(err)
	}
	return id
}

func newCloud(c *stacktest.Session, token string, refresh func(context.Context) error) *stacktest.Cloud {
	return stacktest.NewCloudFor(cloud.Config{
		Address: c.Server.URL, SignInAddress: c.Server.AccountURL, HTTP: c.NewHTTP(), Token: func() string { return token },
		Refresh: func(ctx context.Context, _ string) error { return refresh(ctx) }, Roots: c.Roots,
		Now: c.Clock.Now, Clock: c.Clock, Jitter: stacktest.NewJitter(0),
	})
}

func TestCloud_AppendsACatalogEntryAndReadsItBack(t *testing.T) {
	c := stacktest.StartSession(t, stacktest.DefaultPlan)
	entry := c.NewCatalogEntry(t, nil, newVaultID(t), true, []byte("sealed body"))

	response, err := c.Cloud.AppendCatalogEntry(t.Context(), entry)
	if err != nil {
		t.Fatal(err)
	}

	if !response.GetCommitted() {
		t.Fatal("the entry was not committed")
	}
	entries, err := c.Cloud.GetCatalog(t.Context(), 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].GetVersion() != 1 || !bytes.Equal(entries[0].GetEncBody(), []byte("sealed body")) {
		t.Errorf("catalog = %v, want the one entry appended", entries)
	}
}

func TestCloud_ReservesABlobAndUploadsItsBodyToTheURL(t *testing.T) {
	c := stacktest.StartSession(t, stacktest.DefaultPlan)
	vault := c.CreateVault(t).ID

	uploads, err := c.Cloud.ReserveBlobs(t.Context(), vault, []uint64{4096})
	if err != nil {
		t.Fatal(err)
	}

	if len(uploads) != 1 || uploads[0].Size != 4096 || uploads[0].URL == "" {
		t.Fatalf("uploads = %v, want one of 4096 bytes with a URL", uploads)
	}
	if err := c.Cloud.PutBlob(t.Context(), uploads[0], make([]byte, 4096)); err != nil {
		t.Errorf("PutBlob of the reserved size: %v", err)
	}
	if err := c.Cloud.PutBlob(t.Context(), uploads[0], make([]byte, 10)); err == nil {
		t.Error("PutBlob of another size succeeded, want an error")
	}
}

func TestCloud_ReadsTheChainOfTheAccount(t *testing.T) {
	c := stacktest.StartSession(t, stacktest.DefaultPlan)
	public, err := c.Identity.GetPublicIdentity(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	chain, err := c.Cloud.GetAccountChain(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	if !bytes.Equal(chain, public.Chain) {
		t.Error("the chain of the account differs from the chain of the identity that signed in")
	}
}

func TestCloud_ReturnsTheQuotaTheServerRefusedOn(t *testing.T) {
	c := stacktest.StartSession(t, "prod_tiny")
	vault := c.CreateVault(t).ID

	_, err := c.Cloud.ReserveBlobs(t.Context(), vault, []uint64{700 << 10, 700 << 10})

	var quota syncprotocol.QuotaExceededError
	if !errors.As(err, &quota) || quota.Limit != 1<<20 {
		t.Errorf("error = %v, want QuotaExceededError with the limit of 1 MiB", err)
	}
}

func TestCloud_ReadsNoChangesOfANewVaultAndRejectsAnInvalidRevision(t *testing.T) {
	c := stacktest.StartSession(t, stacktest.DefaultPlan)
	vault := c.CreateVault(t).ID

	page, err := c.Cloud.GetChanges(t.Context(), vault, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.Cloud.CommitRevisions(t.Context(), vault, []*syncv1.Revision{{VaultId: vault}}); err == nil {
		t.Error("CommitRevisions of an invalid revision succeeded, want an error")
	}

	if len(page.GetChanges()) != 0 || page.GetHasMore() {
		t.Errorf("changes of a new vault = %v, want none", page)
	}
}

func TestCloud_WatchKeepsAStreamAliveLongerThanTheTimeoutOfTheRequestClient(t *testing.T) {
	served := httptest.NewServer(slowwatchtest.NewHandler(500 * time.Millisecond))
	t.Cleanup(served.Close)
	hints := stacktest.NewCloudFor(cloud.Config{
		Address: served.URL, SignInAddress: served.URL, HTTP: &http.Client{Timeout: 100 * time.Millisecond}, Stream: &http.Client{},
		Token: func() string { return "t" }, Refresh: nil, Now: stacktest.NewClock(stacktest.GetStart()).Now,
	})
	watch, err := hints.Watch(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := watch.Close(); err != nil {
			t.Error(err)
		}
	})

	event, err := watch.Receive(t.Context())

	if err != nil {
		t.Fatal(err)
	}
	if event.Seq != 4 || event.IsHeartbeat() {
		t.Errorf("event = %+v, want the hint at seq 4", event)
	}
}

func TestCloud_WatchReturnsTheHeartbeatTheServerAnnouncedAndTheVaultIDAsTheLinkWritesIt(t *testing.T) {
	c := stacktest.StartSession(t, stacktest.DefaultPlan)
	vault := c.CreateVault(t)
	c.CommitNote(t, vault, "Shopping list.md", "milk")

	watch, err := c.Cloud.Watch(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := watch.Close(); err != nil {
			t.Error(err)
		}
	})
	event, err := watch.Receive(t.Context())

	if err != nil {
		t.Fatal(err)
	}
	if got := watch.GetHeartbeat(); got <= 0 {
		t.Errorf("heartbeat = %v, want the interval the server announced", got)
	}
	if want := hex.EncodeToString(vault.ID); event.RemoteVaultID != want || event.Seq != 1 {
		t.Errorf("event = %+v, want vault %s at seq 1", event, want)
	}
}

func TestCloud_WatchSignsInOnceAndOpensAgainAfterTheServerEndedTheSession(t *testing.T) {
	c := stacktest.StartSession(t, stacktest.DefaultPlan)
	vault := c.CreateVault(t)
	c.CommitNote(t, vault, "Shopping list.md", "milk")
	signIns := 0
	hints := c.NewCloud(c.Server.URL, func(ctx context.Context) error {
		signIns++
		return c.SignIn(ctx)
	})
	c.Server.EndSessions()

	watch, err := hints.Watch(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := watch.Close(); err != nil {
			t.Error(err)
		}
	})
	event, err := watch.Receive(t.Context())

	if err != nil {
		t.Fatal(err)
	}
	if signIns != 1 {
		t.Errorf("sign-ins = %d, want 1", signIns)
	}
	if want := hex.EncodeToString(vault.ID); event.RemoteVaultID != want {
		t.Errorf("event = %+v, want the vault %s", event, want)
	}
}

func TestCloud_ReadsTheRestoreEpochAndTheKeyThatSignsIt(t *testing.T) {
	own := ownstacktest.Get(t)
	c := stacktest.StartSession(t, stacktest.DefaultPlan)
	id := own.CreateRestoreEpoch(t)

	epoch, key, err := c.Cloud.GetRestoreEpoch(t.Context())

	if err != nil {
		t.Fatal(err)
	}
	if epoch == nil || !bytes.Equal(epoch.GetId(), id) {
		t.Fatalf("epoch = %v, want id %x", epoch, id)
	}
	if err := syncprotocol.CheckRestoreEpoch(key, epoch); err != nil {
		t.Errorf("CheckRestoreEpoch = %v, want nil", err)
	}
}
