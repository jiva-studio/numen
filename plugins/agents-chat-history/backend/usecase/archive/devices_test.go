package archive_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/clock/clocktest"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/domain/conversation"
	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/internal/adapter/records"
	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/internal/testsupport"
	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/ports"
	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/usecase/archive"
)

const vaultID = "writing"

// device is one computer with its own folder of the vault.
type device struct {
	folder *testsupport.Folder
	vaults *archive.Vaults
	synced []string
}

func createDevice(t *testing.T, clock *clocktest.Fake) *device {
	t.Helper()
	d := &device{folder: testsupport.NewFolder(), vaults: nil, synced: nil}
	d.start(clock)
	t.Cleanup(func() { d.stop(t) })
	return d
}

func (d *device) start(clock *clocktest.Fake) {
	d.vaults = archive.NewVaults(func(string) ports.Records { return records.New(d.folder) }, clock)
}

func (d *device) stop(t *testing.T) {
	t.Helper()
	if err := d.vaults.Close(); err != nil {
		t.Error(err)
	}
}

func createDevices(t *testing.T) (*device, *device, *clocktest.Fake) {
	t.Helper()
	clock := &clocktest.Fake{}
	clock.Set(time.Date(2026, 12, 24, 8, 40, 0, 0, time.UTC))
	return createDevice(t, clock), createDevice(t, clock), clock
}

func (d *device) getArchive(t *testing.T) *archive.Archive {
	t.Helper()
	return d.vaults.GetArchive(t.Context(), vaultID)
}

func (d *device) listDeclaredFiles(t *testing.T) []string {
	t.Helper()
	files, err := d.folder.List(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, file := range files {
		if strings.HasPrefix(file.Name, "chat-") {
			names = append(names, file.Name)
		}
	}
	return names
}

func syncDevices(t *testing.T, one, other *device) {
	t.Helper()
	// A file one device removed since the last call is removed on the other, and a file one device has is copied.
	for _, pair := range [][2]*device{{one, other}, {other, one}} {
		removeLost(t, pair[0], pair[1])
	}
	for _, pair := range [][2]*device{{one, other}, {other, one}} {
		copyNew(t, pair[0], pair[1])
	}
	for _, d := range []*device{one, other} {
		d.synced = d.listDeclaredFiles(t)
		archive.CheckFiles(t.Context(), d.vaults, vaultID)
	}
}

func removeLost(t *testing.T, from, to *device) {
	t.Helper()
	left := from.listDeclaredFiles(t)
	for _, name := range from.synced {
		if slices.Contains(left, name) {
			continue
		}
		if err := to.folder.Delete(t.Context(), name); err != nil {
			t.Fatal(err)
		}
	}
}

func copyNew(t *testing.T, from, to *device) {
	t.Helper()
	for _, name := range from.listDeclaredFiles(t) {
		content, err := from.folder.Read(t.Context(), name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := to.folder.Read(t.Context(), name); !errors.Is(err, host.ErrNotExist) {
			continue
		}
		if err := to.folder.Write(t.Context(), name, content); err != nil {
			t.Fatal(err)
		}
	}
}

func finish(t *testing.T, a *archive.Archive, start archive.Start, text string) {
	t.Helper()
	begin(t, a, start)
	output := archive.Output{ChatID: start.ChatID, RunID: start.Reference.RunID, Sequence: 1, Text: text, Status: conversation.Completed}
	if err := a.FinishTurn(t.Context(), output); err != nil {
		t.Fatal(err)
	}
}

func listTitles(t *testing.T, d *device) []string {
	t.Helper()
	list, err := d.getArchive(t).ListChats(t.Context(), archive.Query{})
	if err != nil {
		t.Fatal(err)
	}
	titles := make([]string, len(list.Chats))
	for n, chat := range list.Chats {
		titles[n] = chat.Title
	}
	slices.Sort(titles)
	return titles
}

func listTexts(t *testing.T, d *device) []string {
	t.Helper()
	var texts []string
	for _, message := range getPage(t, d.getArchive(t), archive.Selection{ChatID: chatID}).Messages {
		texts = append(texts, message.Text)
	}
	return texts
}

func TestChatsOfTwoDevicesAreOnBoth(t *testing.T) {
	laptop, desktop, clock := createDevices(t)
	finish(t, laptop.getArchive(t), createQuestion(), "A pack")
	clock.Advance(time.Minute)
	ravens := createQuestion()
	ravens.ChatID, ravens.Text = otherID, "Ravens"
	finish(t, desktop.getArchive(t), ravens, "An unkindness")

	syncDevices(t, laptop, desktop)

	for _, d := range []*device{laptop, desktop} {
		if got := listTitles(t, d); !slices.Equal(got, []string{"Ravens", "Wolves"}) {
			t.Errorf("chats: %q", got)
		}
	}
	if got := listTexts(t, desktop); !slices.Equal(got, []string{createQuestion().Text, "A pack"}) {
		t.Errorf("messages on the other device: %q", got)
	}
}

func TestOneChatKeepsTheTurnsOfTwoDevices(t *testing.T) {
	laptop, desktop, clock := createDevices(t)
	finish(t, laptop.getArchive(t), createQuestion(), "A pack")
	syncDevices(t, laptop, desktop)
	clock.Advance(time.Minute)
	first := createContinuation()
	first.Text = "How many?"
	finish(t, desktop.getArchive(t), first, "Seven")
	clock.Advance(time.Minute)
	second := createContinuation()
	second.Text = "Where?"
	second.Reference = conversation.Reference{RunID: "00000000-0000-4000-8000-00000000000a",
		QuestionID: "00000000-0000-4000-8000-00000000000b", AnswerID: "00000000-0000-4000-8000-00000000000c"}
	finish(t, laptop.getArchive(t), second, "In the north")

	syncDevices(t, laptop, desktop)

	want := []string{createQuestion().Text, "A pack", "How many?", "Seven", "Where?", "In the north"}
	for _, d := range []*device{laptop, desktop} {
		if got := listTexts(t, d); !slices.Equal(got, want) {
			t.Errorf("messages: %q, want %q", got, want)
		}
	}
}

func TestANameGivenOnOneDeviceIsOnTheOther(t *testing.T) {
	laptop, desktop, clock := createDevices(t)
	finish(t, laptop.getArchive(t), createQuestion(), "A pack")
	syncDevices(t, laptop, desktop)
	clock.Advance(time.Minute)
	if err := desktop.getArchive(t).Rename(t.Context(), chatID, "Atlas"); err != nil {
		t.Fatal(err)
	}

	syncDevices(t, laptop, desktop)

	if got := listTitles(t, laptop); !slices.Equal(got, []string{"Atlas"}) {
		t.Fatalf("chats: %q", got)
	}
}

func TestADeletedChatIsDeletedOnTheOtherDevice(t *testing.T) {
	laptop, desktop, _ := createDevices(t)
	finish(t, laptop.getArchive(t), createQuestion(), "A pack")
	syncDevices(t, laptop, desktop)
	if err := desktop.getArchive(t).Delete(t.Context(), chatID); err != nil {
		t.Fatal(err)
	}

	syncDevices(t, laptop, desktop)

	for _, d := range []*device{laptop, desktop} {
		if got := listTitles(t, d); len(got) != 0 {
			t.Errorf("chats: %q", got)
		}
	}
	if _, err := laptop.getArchive(t).GetMessages(t.Context(), archive.Selection{ChatID: chatID}); !errors.Is(err, conversation.ErrMissing) {
		t.Errorf("messages of the deleted chat: %v", err)
	}
}

func TestATurnAddedToAChatDeletedElsewhereStays(t *testing.T) {
	laptop, desktop, clock := createDevices(t)
	finish(t, laptop.getArchive(t), createQuestion(), "A pack")
	syncDevices(t, laptop, desktop)
	clock.Advance(time.Minute)
	if err := desktop.getArchive(t).Delete(t.Context(), chatID); err != nil {
		t.Fatal(err)
	}
	next := createContinuation()
	next.Text = "How many?"
	finish(t, laptop.getArchive(t), next, "Seven")

	syncDevices(t, laptop, desktop)

	for _, d := range []*device{laptop, desktop} {
		if got := listTexts(t, d); !slices.Equal(got, []string{"How many?", "Seven"}) {
			t.Errorf("messages: %q", got)
		}
	}
}

func TestAQuestionWithoutAnAnswerStaysOnItsDevice(t *testing.T) {
	laptop, desktop, _ := createDevices(t)
	begin(t, laptop.getArchive(t), createQuestion())

	syncDevices(t, laptop, desktop)

	if got := listTitles(t, desktop); len(got) != 0 {
		t.Errorf("chats on the other device: %q", got)
	}
	if got := listTitles(t, laptop); !slices.Equal(got, []string{"Wolves"}) {
		t.Errorf("chats: %q", got)
	}
}

func TestAnOpenChatListSeesAChatThatArrives(t *testing.T) {
	laptop, desktop, _ := createDevices(t)
	finish(t, laptop.getArchive(t), createQuestion(), "A pack")
	watched := desktop.getArchive(t)
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	type change struct {
		revision uint64
		err      error
	}
	changed := make(chan change, 1)
	go func() {
		revision, err := watched.Watch(ctx, 0)
		changed <- change{revision: revision, err: err}
	}()

	syncDevices(t, laptop, desktop)

	if got := <-changed; got.err != nil || got.revision == 0 {
		t.Fatalf("watch: %+v", got)
	}
	if got := listTitles(t, desktop); !slices.Equal(got, []string{"Wolves"}) {
		t.Fatalf("chats: %q", got)
	}
}

func copySetting(t *testing.T, from, to *device) {
	t.Helper()
	content, err := from.folder.Read(t.Context(), retentionFile)
	if err != nil {
		t.Fatal(err)
	}
	if err := to.folder.Write(t.Context(), retentionFile, content); err != nil {
		t.Fatal(err)
	}
	archive.CheckFiles(t.Context(), to.vaults, vaultID)
}

func TestAPeriodSetOnOneDeviceIsUsedOnTheOther(t *testing.T) {
	laptop, desktop, clock := createDevices(t)
	finish(t, laptop.getArchive(t), createQuestion(), "A pack")
	syncDevices(t, laptop, desktop)
	setPeriod(t, laptop.getArchive(t), "days", 1)

	syncDevices(t, laptop, desktop)

	if got := listTitles(t, desktop); !slices.Equal(got, []string{"Wolves"}) {
		t.Fatalf("chats before the deadline: %q", got)
	}
	clock.Advance(24 * time.Hour)
	if got := listTitles(t, desktop); !slices.Equal(got, []string{"Wolves"}) {
		t.Fatalf("chats in the day after the deadline: %q", got)
	}
	passWait(t, desktop.getArchive(t), clock)
	if got := listTitles(t, desktop); len(got) != 0 {
		t.Fatalf("chats: %q", got)
	}
}

const week = 7 * 24 * time.Hour

func TestATurnThatArrivesAfterAnAbsenceKeepsTheChat(t *testing.T) {
	laptop, phone, clock := createDevices(t)
	finish(t, laptop.getArchive(t), createQuestion(), "A pack")
	setPeriod(t, laptop.getArchive(t), "months", 1)
	syncDevices(t, laptop, phone)
	laptop.stop(t)
	clock.Advance(3 * week)
	next := createContinuation()
	next.Text = "How many?"
	finish(t, phone.getArchive(t), next, "Seven")
	clock.Advance(2 * week)

	laptop.start(clock)
	passMinutes(t, laptop.getArchive(t), clock)
	syncDevices(t, laptop, phone)
	passWait(t, laptop.getArchive(t), clock)
	syncDevices(t, laptop, phone)

	for _, d := range []*device{laptop, phone} {
		if got := listTexts(t, d); !slices.Equal(got, []string{createQuestion().Text, "A pack", "How many?", "Seven"}) {
			t.Errorf("messages: %q", got)
		}
	}
}

func TestAPeriodThatArrivesAfterAnAbsenceKeepsTheChats(t *testing.T) {
	laptop, phone, clock := createDevices(t)
	finish(t, laptop.getArchive(t), createQuestion(), "A pack")
	setPeriod(t, laptop.getArchive(t), "months", 1)
	syncDevices(t, laptop, phone)
	laptop.stop(t)
	setPeriod(t, phone.getArchive(t), "forever", 0)
	clock.Advance(5 * week)

	laptop.start(clock)
	passMinutes(t, laptop.getArchive(t), clock)
	copySetting(t, phone, laptop)
	passWait(t, laptop.getArchive(t), clock)
	syncDevices(t, laptop, phone)

	for _, d := range []*device{laptop, phone} {
		if got := listTitles(t, d); !slices.Equal(got, []string{"Wolves"}) {
			t.Errorf("chats: %q", got)
		}
	}
}

func createDeviceWithExpiredChat(t *testing.T) (*device, *clocktest.Fake) {
	t.Helper()
	laptop, _, clock := createDevices(t)
	finish(t, laptop.getArchive(t), createQuestion(), "A pack")
	setPeriod(t, laptop.getArchive(t), "days", 1)
	clock.Advance(24 * time.Hour)
	passMinutes(t, laptop.getArchive(t), clock)
	return laptop, clock
}

func TestAnAbsenceStartsTheDayOfWaitingAgain(t *testing.T) {
	laptop, clock := createDeviceWithExpiredChat(t)
	laptop.stop(t)
	clock.Advance(5 * week)

	laptop.start(clock)
	passMinutes(t, laptop.getArchive(t), clock)

	if got := listTitles(t, laptop); !slices.Equal(got, []string{"Wolves"}) {
		t.Fatalf("chats after the absence: %q", got)
	}
	passWait(t, laptop.getArchive(t), clock)
	if got := listTitles(t, laptop); len(got) != 0 {
		t.Fatalf("chats: %q", got)
	}
}

func TestANewTurnEndsTheWait(t *testing.T) {
	laptop, clock := createDeviceWithExpiredChat(t)
	clock.Advance(12 * time.Hour)
	finish(t, laptop.getArchive(t), createContinuation(), "Seven")

	for _, pause := range []time.Duration{12 * time.Hour, 13 * time.Hour} {
		clock.Advance(pause)
		passMinutes(t, laptop.getArchive(t), clock)
		if got := listTitles(t, laptop); !slices.Equal(got, []string{"Wolves"}) {
			t.Fatalf("chats: %q", got)
		}
	}
}

func TestAChatExpiresInShortDailyRuns(t *testing.T) {
	laptop, clock := createDeviceWithExpiredChat(t)
	laptop.stop(t)
	clock.Advance(26 * time.Hour)

	laptop.start(clock)
	if got := listTitles(t, laptop); !slices.Equal(got, []string{"Wolves"}) {
		t.Fatalf("chats at the start of the run: %q", got)
	}
	passMinutes(t, laptop.getArchive(t), clock)

	if got := listTitles(t, laptop); len(got) != 0 {
		t.Fatalf("chats: %q", got)
	}
}

func TestTheLastPeriodOfTwoDevicesIsUsedOnBoth(t *testing.T) {
	laptop, desktop, clock := createDevices(t)
	finish(t, laptop.getArchive(t), createQuestion(), "A pack")
	syncDevices(t, laptop, desktop)
	setPeriod(t, laptop.getArchive(t), "days", 1)
	setPeriod(t, desktop.getArchive(t), "forever", 0)

	copySetting(t, desktop, laptop)

	clock.Advance(24 * 365 * time.Hour)
	for _, d := range []*device{laptop, desktop} {
		if got := listTitles(t, d); !slices.Equal(got, []string{"Wolves"}) {
			t.Errorf("chats: %q", got)
		}
	}
}

func TestTheDeletionOfTheChatsKeepsThePeriod(t *testing.T) {
	laptop, _, _ := createDevices(t)
	a := laptop.getArchive(t)
	finish(t, a, createQuestion(), "A pack")
	setPeriod(t, a, "months", 6)
	want, err := archive.GetRetention(t.Context(), a)
	if err != nil {
		t.Fatal(err)
	}
	if err := laptop.vaults.PrepareClear(t.Context(), vaultID); err != nil {
		t.Fatal(err)
	}
	if err := laptop.vaults.FinishClear(t.Context(), vaultID); err != nil {
		t.Fatal(err)
	}
	if got, err := archive.GetRetention(t.Context(), a); err != nil || got != want {
		t.Fatalf("period: %+v, %v, want %+v", got, err, want)
	}
}
