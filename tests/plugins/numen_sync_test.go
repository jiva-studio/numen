package plugins

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

const (
	accountPlugin = "numen-account"

	// arrivalLimit holds the ten seconds a note settles before it is sent.
	arrivalLimit    = time.Minute
	arrivalInterval = 200 * time.Millisecond
)

// syncStand is the test stack of tests/server: the real sync server and account server, the payment stand-in and the
// control API of the stand.
type syncStand struct {
	server        string
	accountServer string
	rootKey       string
	payment       string
	control       string
}

func TestSyncSendsANoteCreatedWhileNumenWasClosed(t *testing.T) {
	first, second := startTwoSyncedComputers(t, map[string]string{"Beds.md": "Rows of beans.\n"})
	second.waitForNote(t, "Beds.md", "Rows of beans.\n")

	first.stop()
	const text = "Order peas in March.\n"
	note := filepath.Join(first.vault, "Seeds.md")
	if err := os.WriteFile(note, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	// Numen Sync sends a note ten seconds after its last change. This one is older.
	written := time.Date(2026, time.March, 1, 9, 0, 0, 0, time.UTC)
	if err := os.Chtimes(note, written, written); err != nil {
		t.Fatal(err)
	}
	first.restart(t)

	second.waitForNote(t, "Seeds.md", text)
	if got := readNote(t, first, "Seeds.md"); got != text {
		t.Errorf("the note on the computer that wrote it holds %q, want %q", got, text)
	}
}

func TestSyncSendsANoteCreatedRightBeforeSuspend(t *testing.T) {
	first, second := startTwoSyncedComputers(t, map[string]string{"Beds.md": "Rows of beans.\n"})
	second.waitForNote(t, "Beds.md", "Rows of beans.\n")

	const text = "Water the beans.\n"
	second.writeNote(t, "Today.md", text)
	// The application of a phone calls Suspend. Only its last pass sends a note younger than ten seconds.
	second.suspend(t)
	second.stop()

	first.waitForNote(t, "Today.md", text)
}

func TestSyncDoesNotSendADownloadedFileAgain(t *testing.T) {
	const text = "beans,40\npeas,25\n"
	_, second := startTwoSyncedComputers(t, map[string]string{"Beds.md": "Rows of beans.\n", "Harvest.csv": text}, embeddingsPlugin, llmConnectionsPlugin)
	// The core reports what its index holds only when it has a model.
	second.connectEmbeddings(t, startEmbeddingServer(t))
	second.waitForNote(t, "Beds.md", "Rows of beans.\n")
	second.waitForFileInCloud(t, "Harvest.csv")
	stand, remoteID := readSyncStand(t), second.waitForSyncedVault(t, "garden")
	before := stand.readSequence(t, remoteID)

	var fetched struct {
		Error  string `json:"error"`
		Detail string `json:"detail"`
	}
	if err := second.call(t.Context(), "numen.v1.FileService/FetchFile", map[string]string{"path": "Harvest.csv"}, &fetched); err != nil || fetched.Error != "" {
		t.Fatalf("the file was not downloaded: %v %+v", err, fetched)
	}
	if got := readNote(t, second, "Harvest.csv"); got != text {
		t.Fatalf("the downloaded file holds %q, want %q", got, text)
	}
	// Once the core has indexed the file, it tells Numen Sync of a new file.
	second.waitForIndexedExtension(t, "csv")
	second.suspend(t)

	if after := stand.readSequence(t, remoteID); after != before {
		t.Errorf("the last change of the synced vault was %s before the download and is %s after it", before, after)
	}
}

func TestSyncKeepsAFileInTheCloudAfterTheIdentityIsRestored(t *testing.T) {
	for name, restore := range map[string]func(c *core, t *testing.T){
		"while Numen Sync runs":          (*core).reinstateIdentity,
		"while Numen Sync is turned off": (*core).reinstateIdentityWithoutSync,
	} {
		t.Run(name, func(t *testing.T) {
			const heavy, text = "Harvest.csv", "beans,40\npeas,25\n"
			first, second := startTwoSyncedComputers(t, map[string]string{"Beds.md": "Rows of beans.\n", heavy: text})
			second.waitForNote(t, "Beds.md", "Rows of beans.\n")
			second.waitForFileInCloud(t, heavy)
			second.suspend(t)

			restore(second, t)
			second.writeNote(t, "Today.md", "Water the beans.\n")
			second.suspend(t)
			first.waitForNote(t, "Today.md", "Water the beans.\n")
			first.suspend(t)

			if got, err := os.ReadFile(filepath.Join(first.vault, heavy)); err != nil || string(got) != text {
				t.Errorf("the other computer holds %q (%v), want %q", got, err, text)
			}
			second.waitForFileInCloud(t, heavy)
		})
	}
}

func TestSyncKeepsAFileInTheCloudAfterTheIndexIsLost(t *testing.T) {
	const heavy, text = "Harvest.csv", "beans,40\npeas,25\n"
	first, second := startTwoSyncedComputers(t, map[string]string{"Beds.md": "Rows of beans.\n", heavy: text})
	second.waitForNote(t, "Beds.md", "Rows of beans.\n")
	second.waitForFileInCloud(t, heavy)
	second.suspend(t)

	second.stop()
	second.deleteIndex(t)
	second.restart(t)
	second.writeNote(t, "Today.md", "Water the beans.\n")
	second.suspend(t)
	first.waitForNote(t, "Today.md", "Water the beans.\n")
	first.suspend(t)

	if got, err := os.ReadFile(filepath.Join(first.vault, heavy)); err != nil || string(got) != text {
		t.Errorf("the other computer holds %q (%v), want %q", got, err, text)
	}
	second.waitForFileInCloud(t, heavy)

	second.removeFile(t, heavy)
	second.resume(t)
	first.resume(t)
	first.waitForNoFile(t, heavy)
}

func TestSyncDropsTheFilesInTheCloudOfAnotherIdentity(t *testing.T) {
	const heavy, text = "Harvest.csv", "beans,40\npeas,25\n"
	first, second := startTwoSyncedComputers(t, map[string]string{"Beds.md": "Rows of beans.\n", heavy: text})
	second.waitForFileInCloud(t, heavy)

	second.deleteIdentity(t)
	second.stop()
	second.createIdentity(t)
	second.restart(t)
	second.buyPlan(t, readSyncStand(t))
	// Numen Sync drops the vault of the first identity and syncs it again as a new one.
	second.waitForSyncedVault(t, "garden")

	if files, err := second.listFiles(t.Context()); err != nil || slices.ContainsFunc(files, func(one listedFile) bool { return one.Path == heavy }) {
		t.Errorf("the folder holds %+v (%v), want no file of the first identity in the cloud", files, err)
	}
	first.suspend(t)
	if got := readNote(t, first, heavy); got != text {
		t.Errorf("the other computer holds %q, want %q", got, text)
	}
}

func (c *core) deleteIndex(t *testing.T) {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(c.state, "index.db*"))
	if err != nil || len(files) == 0 {
		t.Fatalf("the index files are %v: %v", files, err)
	}
	for _, file := range files {
		if err := os.Remove(file); err != nil {
			t.Fatal(err)
		}
	}
}

func (c *core) removeFile(t *testing.T, path string) {
	t.Helper()
	var removed struct {
		Error string `json:"error"`
	}
	if err := c.call(t.Context(), "numen.v1.FileService/RemoveFile", map[string]string{"path": path}, &removed); err != nil || removed.Error != "" {
		t.Fatalf("the file was not removed: %v %s", err, removed.Error)
	}
}

func (c *core) waitForNoFile(t *testing.T, path string) {
	t.Helper()
	waitFor(t, "the removal of "+path, func(context.Context) error {
		_, err := os.Stat(filepath.Join(c.vault, path))
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		if err == nil {
			return errors.New("the file is still on the disk")
		}
		return err
	})
}

func (c *core) reinstateIdentity(t *testing.T) {
	t.Helper()
	c.deleteIdentity(t)
	c.startRestore(t)
	c.waitForPaidPlan(t)
}

func (c *core) reinstateIdentityWithoutSync(t *testing.T) {
	t.Helper()
	c.deleteIdentity(t)
	c.stop()
	repo, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	settings, plugins := filepath.Join(c.state, "numen.json"), getSyncPlugins(readSyncStand(t), nil)
	writeSettings(t, repo, settings, map[string]map[string]any{accountPlugin: plugins[accountPlugin]})
	c.restart(t)
	c.startRestore(t)
	c.waitForPaidPlan(t)
	c.stop()
	writeSettings(t, repo, settings, plugins)
	c.restart(t)
}

func (c *core) deleteIdentity(t *testing.T) {
	t.Helper()
	if err := c.call(t.Context(), "numen.v1.IdentityService/DeleteIdentity", struct{}{}, &struct{}{}); err != nil {
		t.Fatal(err)
	}
}

func (c *core) startRestore(t *testing.T) {
	t.Helper()
	var started struct {
		Error  string `json:"error"`
		Detail string `json:"detail"`
	}
	request := map[string]any{"words": strings.Fields(c.words), "confirmUnmarked": true}
	if err := c.call(t.Context(), "numen.v1.IdentityService/StartRestore", request, &started); err != nil || started.Error != "" {
		t.Fatalf("the identity was not restored: %v %+v", err, started)
	}
}

func (c *core) writeNote(t *testing.T, path, text string) {
	t.Helper()
	var saved struct {
		Error string `json:"error"`
	}
	note := map[string]string{"path": path, "text": text}
	if err := c.call(t.Context(), "numen.v1.FileService/WriteTextFile", note, &saved); err != nil || saved.Error != "" {
		t.Fatalf("the note was not saved: %v %s", err, saved.Error)
	}
}

func TestSyncMakesABookSearchableWithoutItsReader(t *testing.T) {
	const book, words = "Tides.epub", "The tide comes in twice a day and covers the path along the lower rocks."
	reading := []string{epubReaderPlugin, embeddingsPlugin, llmConnectionsPlugin}
	first, second := startSyncedPair(t, map[string]string{book: createBook(t, words)}, reading, reading[1:])
	var isEmbedded atomic.Bool
	// The address of the server is a part of the recipe of a vector, so both devices use one server.
	server := startEmbeddingServer(t, func(text string) bool { return isEmbedded.Load() && strings.Contains(text, words) })
	first.connectEmbeddings(t, server)
	first.waitForVectors(t, "1")
	// The core writes the vectors into their files when it ends.
	first.restart(t)
	second.waitForFileInCloud(t, book)
	second.waitForDataFile(t, "texts/*.text.gz")
	second.waitForDataFile(t, "embeddings/*.db")
	// The core reads every file that arrived when it starts.
	second.restart(t)
	isEmbedded.Store(true)
	second.connectEmbeddings(t, server)
	second.waitForVectors(t, "1")

	for query, mode := range map[string]string{"When does the ocean rise?": "SEARCH_MODE_MEANING", "lower rocks": "SEARCH_MODE_WORDS"} {
		want, got := first.searchText(t, query, mode), second.searchText(t, query, mode)
		if len(got) == 0 || got[0].Path != book || !slices.Equal(got, want) {
			t.Errorf("%q found %+v without the reader, want %+v", query, got, want)
		}
	}
	if _, err := os.Stat(filepath.Join(second.vault, book)); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the book was downloaded: %v", err)
	}
}

func TestSyncDeletesTheTextOfADeletedBookOnBothComputers(t *testing.T) {
	const book, moved = "Tides.epub", "Low tide.epub"
	reading := []string{epubReaderPlugin, embeddingsPlugin, llmConnectionsPlugin}
	notes := map[string]string{book: createBook(t, "The tide comes in twice a day and covers the path along the lower rocks.")}
	first, second := startSyncedPair(t, notes, reading, nil)
	first.connectEmbeddings(t, startEmbeddingServer(t))
	second.waitForFileInCloud(t, book)
	second.waitForDataFile(t, "texts/*.text.gz")

	if err := os.Rename(filepath.Join(first.vault, book), filepath.Join(first.vault, moved)); err != nil {
		t.Fatal(err)
	}
	second.waitForFileInCloud(t, moved)
	for _, c := range []*core{first, second} {
		if texts := c.listTextFiles(t); len(texts) != 1 {
			t.Fatalf("the texts after the move are %v, want the one of the book", texts)
		}
	}

	if err := os.Remove(filepath.Join(first.vault, moved)); err != nil {
		t.Fatal(err)
	}
	for _, c := range []*core{first, second} {
		c.waitForNoTexts(t)
	}
}

func TestSyncSendsNoRemovalAfterItsDataIsDeletedOnAComputer(t *testing.T) {
	const book = "Tides.epub"
	reading := []string{epubReaderPlugin, embeddingsPlugin, llmConnectionsPlugin}
	notes := map[string]string{book: createBook(t, "The tide comes in twice a day and covers the path along the lower rocks.")}
	first, second := startSyncedPair(t, notes, reading, nil)
	first.connectEmbeddings(t, startEmbeddingServer(t))
	second.waitForFileInCloud(t, book)
	second.waitForDataFile(t, "texts/*.text.gz")
	stand, remoteID := readSyncStand(t), second.waitForSyncedVault(t, "garden")
	first.suspend(t)
	first.stop()
	second.suspend(t)
	before := stand.readSequence(t, remoteID)

	if err := second.call(t.Context(), "numen.v1.PluginDataService/DeletePluginData", map[string]string{"pluginId": "md.numen.sync"}, &struct{}{}); err != nil {
		t.Fatal(err)
	}
	if files, err := second.listFiles(t.Context()); err != nil || slices.ContainsFunc(files, func(one listedFile) bool { return one.Path == book }) {
		t.Errorf("the folder holds %+v (%v), want no file in the cloud", files, err)
	}
	second.waitForNoTexts(t)
	second.connectVault(t, map[string]any{"mode": "new"})
	second.writeNote(t, "Today.md", "Water the beans.\n")
	second.suspend(t)

	if after := stand.readSequence(t, remoteID); after != before {
		t.Errorf("the last change of the synced vault was %s before the data was deleted and is %s after it", before, after)
	}
	first.restart(t)
	first.suspend(t)
	if _, err := os.Stat(filepath.Join(first.vault, book)); err != nil {
		t.Errorf("the other computer lost the book: %v", err)
	}
	if texts := first.listTextFiles(t); len(texts) != 1 {
		t.Errorf("the texts of the other computer are %v, want the one of the book", texts)
	}
}

func TestTheTextOfADeletedBookIsDeletedInAVaultNumenSyncDoesNotServe(t *testing.T) {
	for name, hasIdentity := range map[string]bool{"without an identity": false, "with an identity that did not choose Numen Sync": true} {
		t.Run(name, func(t *testing.T) {
			const book = "Tides.epub"
			c := startCore(t, map[string]string{book: createBook(t, "The tide comes in twice a day.")}, map[string]map[string]any{
				syncPlugin:       {"server": "http://sync.garden.test", "signInServer": "http://account.garden.test"},
				epubReaderPlugin: nil, embeddingsPlugin: nil, llmConnectionsPlugin: nil,
			})
			if hasIdentity {
				c.createIdentity(t)
				c.restart(t)
			}
			c.connectEmbeddings(t, startEmbeddingServer(t))
			c.waitForDataFile(t, "texts/*.text.gz")

			if err := os.Remove(filepath.Join(c.vault, book)); err != nil {
				t.Fatal(err)
			}

			c.waitForNoTexts(t)
		})
	}
}

func (c *core) waitForNoTexts(t *testing.T) {
	t.Helper()
	waitFor(t, "the end of the texts", func(context.Context) error {
		if texts := c.listTextFiles(t); len(texts) != 0 {
			return fmt.Errorf("the texts are %v", texts)
		}
		return nil
	})
}

func (c *core) listTextFiles(t *testing.T) []string {
	t.Helper()
	names, err := filepath.Glob(filepath.Join(c.vault, ".numen/texts/*.text.gz"))
	if err != nil {
		t.Fatal(err)
	}
	return names
}

type foundText struct {
	Path     string `json:"path"`
	Text     string `json:"text"`
	Selector string `json:"selector"`
}

func (c *core) searchText(t *testing.T, query, mode string) []foundText {
	t.Helper()
	var found struct {
		Results []foundText `json:"results"`
	}
	if err := c.call(t.Context(), "numen.v1.SearchService/SearchText", map[string]string{"query": query, "mode": mode}, &found); err != nil {
		t.Fatal(err)
	}
	return found.Results
}

func (c *core) waitForDataFile(t *testing.T, mask string) {
	t.Helper()
	waitFor(t, "a file "+mask, func(context.Context) error {
		names, err := filepath.Glob(filepath.Join(c.vault, ".numen", mask))
		if err == nil && len(names) == 0 {
			err = fs.ErrNotExist
		}
		return err
	})
}

func startTwoSyncedComputers(t *testing.T, notes map[string]string, otherPlugins ...string) (*core, *core) {
	t.Helper()
	return startSyncedPair(t, notes, otherPlugins, otherPlugins)
}

func getSyncPlugins(stand syncStand, others []string) map[string]map[string]any {
	plugins := map[string]map[string]any{
		accountPlugin: {"server": stand.accountServer},
		syncPlugin: {
			"server": stand.server, "signInServer": stand.accountServer, "epochRootKey": stand.rootKey,
			"syncIntervalSeconds": 1, "removalDelaySeconds": 1,
		},
	}
	for _, name := range others {
		plugins[name] = nil
	}
	return plugins
}

func startSyncedPair(t *testing.T, notes map[string]string, ofFirst, ofSecond []string) (*core, *core) {
	t.Helper()
	stand := readSyncStand(t)
	first := startCore(t, notes, getSyncPlugins(stand, ofFirst))
	words := first.createIdentity(t)
	first.restart(t)
	first.buyPlan(t, stand)
	first.connectVault(t, map[string]any{"mode": "new"})

	second := startCore(t, nil, getSyncPlugins(stand, ofSecond))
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
		control: read("NUMEN_SYNC_TEST_STAND_URL"),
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
	c.waitForPaidPlan(t)
}

func (c *core) waitForPaidPlan(t *testing.T) {
	t.Helper()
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
		"period_end": {strconv.FormatInt(time.Date(2100, time.January, 1, 0, 0, 0, 0, time.UTC).Unix(), 10)},
	}
	request, err := http.NewRequestWithContext(t.Context(), http.MethodPost, s.payment+"/pay?"+payment.Encode(), http.NoBody)
	if err != nil {
		t.Fatal(err)
	}
	sendToStand(t, request)
}

func (s syncStand) readSequence(t *testing.T, remoteID string) string {
	t.Helper()
	request, err := http.NewRequestWithContext(t.Context(), http.MethodGet, s.control+"/vaults/"+remoteID+"/sequence", http.NoBody)
	if err != nil {
		t.Fatal(err)
	}
	var answer struct {
		Sequence string `json:"sequence"`
	}
	if err := json.Unmarshal(sendToStand(t, request), &answer); err != nil || answer.Sequence == "" {
		t.Fatalf("the stand has no sequence of the vault %s: %v", remoteID, err)
	}
	return answer.Sequence
}

func sendToStand(t *testing.T, request *http.Request) []byte {
	t.Helper()
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	answer, err := io.ReadAll(response.Body)
	if err := errors.Join(err, response.Body.Close()); err != nil {
		t.Fatal(err)
	}
	if response.StatusCode != http.StatusOK {
		t.Fatalf("%s: %s: %s", request.URL, response.Status, answer)
	}
	return answer
}

func (c *core) suspend(t *testing.T) {
	t.Helper()
	if err := c.call(t.Context(), "md.numen.sync/Suspend", struct{}{}, &struct{}{}); err != nil {
		t.Fatal(err)
	}
}

func (c *core) resume(t *testing.T) {
	t.Helper()
	if err := c.call(t.Context(), "md.numen.sync/Resume", struct{}{}, &struct{}{}); err != nil {
		t.Fatal(err)
	}
}

func (c *core) waitForFileInCloud(t *testing.T, path string) {
	t.Helper()
	waitFor(t, path+" in the cloud", func(ctx context.Context) error {
		files, err := c.listFiles(ctx)
		if err != nil {
			return err
		}
		for _, entry := range files {
			if entry.Path == path && entry.IsAbsent {
				return nil
			}
		}
		return fmt.Errorf("the folder holds %+v", files)
	})
}

type listedFile struct {
	Path     string `json:"path"`
	IsAbsent bool   `json:"isAbsent"`
}

func (c *core) listFiles(ctx context.Context) ([]listedFile, error) {
	var folder struct {
		Entries []listedFile `json:"entries"`
	}
	err := c.call(ctx, "numen.v1.FileService/ListFiles", struct{}{}, &folder)
	return folder.Entries, err
}

func (c *core) waitForIndexedExtension(t *testing.T, extension string) {
	t.Helper()
	waitFor(t, "the index of the "+extension+" file", func(ctx context.Context) error {
		var stats struct {
			Error      string `json:"error"`
			Extensions []struct {
				Extension   string `json:"extension"`
				SourceCount string `json:"sourceCount"`
			} `json:"extensions"`
		}
		if err := c.call(ctx, "numen.v1.SearchService/GetIndexStats", struct{}{}, &stats); err != nil {
			return err
		}
		if stats.Error != "" {
			return fmt.Errorf("the core gave no index statistics: %s", stats.Error)
		}
		for _, one := range stats.Extensions {
			if one.Extension == extension && one.SourceCount != "" {
				return nil
			}
		}
		return fmt.Errorf("the index holds %+v", stats.Extensions)
	})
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
