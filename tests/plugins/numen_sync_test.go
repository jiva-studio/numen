package plugins

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

const (
	accountPlugin = "numen-account"

	// arrivalLimit holds the ten seconds a note settles before it is sent.
	arrivalLimit    = time.Minute
	arrivalInterval = 200 * time.Millisecond
	paidPeriod      = 30 * 24 * time.Hour
)

type machineClock struct{}

func (machineClock) Now() time.Time { return time.Now() }

// syncStand is the test stack of tests/server: the real sync server and account server, and the payment stand-in.
type syncStand struct {
	server        string
	accountServer string
	rootKey       string
	payment       string
}

func TestSyncSendsANoteWrittenWhileNumenWasClosed(t *testing.T) {
	first, second := startTwoSyncedComputers(t, map[string]string{"Beds.md": "Rows of beans.\n"})
	second.waitForNote(t, "Beds.md", "Rows of beans.\n")

	first.stop()
	const text = "Order peas in March.\n"
	note := filepath.Join(first.vault, "Seeds.md")
	if err := os.WriteFile(note, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	// Numen Sync sends a note ten seconds after its last change. This one is older when Numen starts.
	written := machineClock{}.Now().Add(-time.Minute)
	if err := os.Chtimes(note, written, written); err != nil {
		t.Fatal(err)
	}
	first.restart(t)

	second.waitForNote(t, "Seeds.md", text)
	if got := readNote(t, first, "Seeds.md"); got != text {
		t.Errorf("the note on the computer that wrote it holds %q, want %q", got, text)
	}
}

// startTwoSyncedComputers starts two installations of one person whose vaults are one synced vault. The first one has
// the notes and buys the plan, the second one starts with an empty vault and the recovery words.
func startTwoSyncedComputers(t *testing.T, notes map[string]string) (*core, *core) {
	t.Helper()
	stand := readSyncStand(t)
	plugins := map[string]map[string]any{
		accountPlugin: {"server": stand.accountServer},
		syncPlugin: {
			"server": stand.server, "signInServer": stand.accountServer, "epochRootKey": stand.rootKey,
			"syncIntervalSeconds": 1, "removalDelaySeconds": 1,
		},
	}

	first := startCore(t, notes, plugins)
	words := first.createIdentity(t)
	first.restart(t)
	first.buyPlan(t, stand)
	first.connectVault(t, map[string]any{"mode": "new"})

	second := startCore(t, nil, plugins)
	second.restoreIdentity(t, words)
	second.restart(t)
	second.connectVault(t, map[string]any{"mode": "existing", "remoteId": second.waitForSyncedVault(t, "garden")})
	return first, second
}

func readSyncStand(t *testing.T) syncStand {
	t.Helper()
	if os.Getenv("NUMEN_SYNC_TEST_URL") == "" && os.Getenv("NUMEN_SYNC_TEST_REQUIRED") != "1" {
		t.Skip("no sync server: make sync_stack_up, then eval \"$(make -s sync_stack_env)\"")
	}
	read := func(name string) string {
		value := os.Getenv(name)
		if value == "" {
			t.Fatalf("%s is not set: the stand gives every setting of a server", name)
		}
		if strings.Contains(value, "numen.md") {
			t.Fatalf("%s is the production address %s", name, value)
		}
		return value
	}
	return syncStand{
		server: read("NUMEN_SYNC_TEST_URL"), accountServer: read("NUMEN_ACCOUNT_TEST_URL"),
		rootKey: read("NUMEN_SYNC_TEST_ROOT_KEY"), payment: read("NUMEN_SYNC_TEST_PAYMENT_URL"),
	}
}

func (c *core) buyPlan(t *testing.T, stand syncStand) {
	t.Helper()
	var offer struct {
		Plans []struct {
			ID string `json:"id"`
		} `json:"plans"`
	}
	waitFor(t, "the plans of the account server", func(ctx context.Context) error {
		if err := c.call(ctx, "md.numen.account/ListPlans", struct{}{}, &offer); err != nil {
			return err
		}
		if len(offer.Plans) == 0 {
			return errors.New("the account server sells no plan")
		}
		return nil
	})
	var checkout struct {
		CheckoutURL string `json:"checkoutUrl"`
	}
	order := map[string]string{"plan": offer.Plans[0].ID, "requestId": "garden-plan"}
	if err := c.call(t.Context(), "md.numen.account/CreateCheckout", order, &checkout); err != nil {
		t.Fatal(err)
	}
	stand.pay(t, checkout.CheckoutURL)
	waitFor(t, "the paid plan", func(ctx context.Context) error {
		var subscription struct {
			Phase string `json:"phase"`
		}
		if err := c.call(ctx, "md.numen.account/GetSubscription", struct{}{}, &subscription); err != nil {
			return err
		}
		if subscription.Phase != "active" {
			return fmt.Errorf("the subscription is %q", subscription.Phase)
		}
		return nil
	})
}

func (s syncStand) pay(t *testing.T, checkoutURL string) {
	t.Helper()
	page, err := url.Parse(checkoutURL)
	if err != nil {
		t.Fatal(err)
	}
	payment := url.Values{
		"checkout":   {page.Query().Get("_ptxn")},
		"period_end": {strconv.FormatInt(machineClock{}.Now().Add(paidPeriod).Unix(), 10)},
	}
	request, err := http.NewRequestWithContext(t.Context(), http.MethodPost, s.payment+"/pay?"+payment.Encode(), http.NoBody)
	if err != nil {
		t.Fatal(err)
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	answer, err := io.ReadAll(response.Body)
	if err := errors.Join(err, response.Body.Close()); err != nil {
		t.Fatal(err)
	}
	if response.StatusCode != http.StatusOK {
		t.Fatalf("the payment of %s: %s: %s", checkoutURL, response.Status, answer)
	}
}

func (c *core) connectVault(t *testing.T, choice map[string]any) {
	t.Helper()
	choice["vaultId"] = c.getVaultState(t).ID
	// Numen Sync refuses the vault until its sign-in has read the plan.
	waitFor(t, "the connection of the vault", func(ctx context.Context) error {
		return c.call(ctx, "md.numen.sync/ConnectVault", choice, &struct{}{})
	})
}

func (c *core) waitForSyncedVault(t *testing.T, name string) string {
	t.Helper()
	var remoteID string
	waitFor(t, "the synced vault "+name, func(ctx context.Context) error {
		var list struct {
			Vaults []struct {
				RemoteID string `json:"remoteId"`
				Name     string `json:"name"`
			} `json:"vaults"`
		}
		if err := c.call(ctx, "md.numen.sync/ListRemoteVaults", struct{}{}, &list); err != nil {
			return err
		}
		for _, vault := range list.Vaults {
			if vault.Name == name {
				remoteID = vault.RemoteID
				return nil
			}
		}
		return fmt.Errorf("the synced vaults are %+v", list.Vaults)
	})
	return remoteID
}

func (c *core) waitForNote(t *testing.T, path, want string) {
	t.Helper()
	waitFor(t, path+" on the other computer", func(context.Context) error {
		text, err := os.ReadFile(filepath.Join(c.vault, path))
		if err != nil {
			return err
		}
		if string(text) != want {
			return fmt.Errorf("the note holds %q, want %q", text, want)
		}
		return nil
	})
}

func waitFor(t *testing.T, subject string, check func(ctx context.Context) error) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), arrivalLimit)
	defer cancel()
	poll := time.NewTicker(arrivalInterval)
	defer poll.Stop()
	for {
		err := check(ctx)
		if err == nil {
			return
		}
		select {
		case <-ctx.Done():
			t.Fatalf("%s did not come in %s: %v", subject, arrivalLimit, err)
		case <-poll.C:
		}
	}
}
