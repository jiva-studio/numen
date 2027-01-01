package model_test

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/clock"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/clock/clocktest"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"

	"github.com/jiva-studio/numen/plugins/engines-speech/backend/domain/language"
	"github.com/jiva-studio/numen/plugins/engines-speech/backend/internal/testsupport"
	"github.com/jiva-studio/numen/plugins/engines-speech/backend/ports"
	"github.com/jiva-studio/numen/plugins/engines-speech/backend/usecase/model"
)

var errOffline = errors.New("no network")

// device is the files and the library of a computer. A file that is not there is downloaded once arrive has it.
type device struct {
	mu      sync.Mutex
	files   map[string]chan struct{}
	fetched []string
	err     error
	noLib   bool
	models  map[string]*testsupport.Recognizer
}

func newDevice() *device {
	return &device{files: map[string]chan struct{}{}, models: map[string]*testsupport.Recognizer{}}
}

func (d *device) setMissing(id string) (arrive func()) {
	d.mu.Lock()
	defer d.mu.Unlock()
	arrived := make(chan struct{})
	d.files[id] = arrived
	return func() { close(arrived) }
}

func (d *device) FetchFile(ctx context.Context, id string) (string, error) {
	d.mu.Lock()
	d.fetched = append(d.fetched, id)
	arrived, err := d.files[id], d.err
	d.mu.Unlock()
	if err != nil {
		return "", err
	}
	if arrived != nil {
		select {
		case <-arrived:
		case <-ctx.Done():
			return "", ctx.Err()
		}
	}
	return "/models/" + id, nil
}

func (d *device) countFetches(id string) int {
	d.mu.Lock()
	defer d.mu.Unlock()
	return len(slices.DeleteFunc(slices.Clone(d.fetched), func(one string) bool { return one != id }))
}

func (d *device) IsAvailable() bool { return !d.noLib }

func (d *device) Open(recognizer, detector string) (ports.Recognizer, error) {
	if detector != "/models/"+language.Detector {
		return nil, errors.New("no detector at " + detector)
	}
	d.models[recognizer] = &testsupport.Recognizer{}
	return d.models[recognizer], nil
}

func getLanguage(t *testing.T, tag string) language.Language {
	t.Helper()
	found, err := language.Find(tag)
	if err != nil {
		t.Fatal(err)
	}
	return found
}

func newHolder(t *testing.T, d *device) (*model.Holder, *clocktest.Fake) {
	t.Helper()
	time := &clocktest.Fake{}
	holder := model.NewHolder(d, model.NewFiles(d.FetchFile, time), time, func(what string, err error) { t.Errorf("%s: %v", what, err) })
	t.Cleanup(holder.Close)
	return holder, time
}

func TestAMissingModelIsDownloadedInTheBackgroundAndUsedOnceThere(t *testing.T) {
	d := newDevice()
	arrive := d.setMissing("en-ru-uk.tzf")
	holder, time := newHolder(t, d)
	russian := getLanguage(t, "ru")

	checked := make(chan error, 1)
	go func() { checked <- holder.Check(t.Context(), russian) }()
	if err := waitWhileAdvancing(checked, time); !errors.Is(err, ports.ErrModelMissing) {
		t.Fatalf("the check of a model that is not there returned %v, want ErrModelMissing", err)
	}
	arrive()
	if err := holder.Wait(t.Context(), russian); err != nil {
		t.Fatal(err)
	}
	if _, end, err := holder.Use(t.Context(), russian); err != nil {
		t.Errorf("the model that arrived is not used: %v", err)
	} else {
		end()
	}
}

func waitWhileAdvancing(done <-chan error, time *clocktest.Fake) error {
	for {
		select {
		case err := <-done:
			return err
		default:
			time.Advance(waitStep)
		}
	}
}

const waitStep = 100 * time.Millisecond

func TestOneDownloadRunsForAllWhoWaitForAModel(t *testing.T) {
	d := newDevice()
	arrive := d.setMissing("en-ru-uk.tzf")
	holder, _ := newHolder(t, d)
	waited := make(chan error, 2)
	for _, tag := range []string{"ru", "uk"} {
		spoken := getLanguage(t, tag)
		go func() { waited <- holder.Wait(t.Context(), spoken) }()
	}
	for d.countFetches(language.Detector) == 0 {
		// Both waits are about to start; the fetch of the detector shows that one has.
		if t.Context().Err() != nil {
			t.Fatal("no wait began")
		}
	}
	arrive()
	if err := errors.Join(<-waited, <-waited); err != nil {
		t.Fatal(err)
	}
}

func TestAFailedDownloadReportsItsCauseAndIsTriedAgain(t *testing.T) {
	d := newDevice()
	d.err = errOffline
	holder, _ := newHolder(t, d)
	russian := getLanguage(t, "ru")
	if err := holder.Wait(t.Context(), russian); !errors.Is(err, ports.ErrNoModel) || !errors.Is(err, errOffline) || errors.Is(err, ports.ErrModelMissing) {
		t.Fatalf("the failed download returned %v", err)
	}
	d.mu.Lock()
	d.err = nil
	d.mu.Unlock()
	if err := holder.Wait(t.Context(), russian); err != nil {
		t.Errorf("the second try returned %v", err)
	}
}

func TestALateDownloadFailureIsReportedUntilTheRetrySucceeds(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		first := make(chan struct{})
		retry := make(chan struct{})
		attempts := 0
		files := model.NewFiles(func(ctx context.Context, id string) (string, error) {
			attempts++
			if attempts == 3 {
				<-ctx.Done()
				return "", ctx.Err()
			}
			if attempts == 1 {
				select {
				case <-first:
					return "", errOffline
				case <-ctx.Done():
					return "", ctx.Err()
				}
			}
			select {
			case <-retry:
				return id, nil
			case <-ctx.Done():
				return "", ctx.Err()
			}
		}, clock.System{})
		defer files.Close()
		if _, err := files.Find(t.Context(), "model"); !errors.Is(err, ports.ErrModelMissing) {
			t.Fatalf("first lookup = %v, want a download in progress", err)
		}
		close(first)
		synctest.Wait()
		if _, err := files.Find(t.Context(), "model"); !errors.Is(err, ports.ErrNoModel) || !errors.Is(err, errOffline) {
			t.Fatalf("second lookup = %v, want the failed download", err)
		}
		synctest.Wait()
		if attempts != 2 {
			t.Fatalf("started %d downloads, want two", attempts)
		}
		close(retry)
		synctest.Wait()
		if _, err := files.Find(t.Context(), "model"); !errors.Is(err, ports.ErrModelMissing) || errors.Is(err, errOffline) {
			t.Fatalf("after the successful retry = %v, want only a new download in progress", err)
		}
	})
}

func TestASecondFileCanFailWhileTheFirstIsDownloading(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		files := model.NewFiles(func(ctx context.Context, id string) (string, error) {
			if id == "detector" {
				return "", errOffline
			}
			<-ctx.Done()
			return "", ctx.Err()
		}, clock.System{})
		defer files.Close()
		if _, err := files.Find(t.Context(), "model", "detector"); !errors.Is(err, ports.ErrNoModel) || !errors.Is(err, errOffline) {
			t.Fatalf("lookup = %v, want the failed detector", err)
		}
	})
}

func TestAComputerWithoutTheLibraryDownloadsNothing(t *testing.T) {
	d := newDevice()
	d.noLib = true
	holder, _ := newHolder(t, d)
	russian := getLanguage(t, "ru")
	_, _, err := holder.Use(t.Context(), russian)
	for _, err := range []error{holder.Check(t.Context(), russian), holder.Wait(t.Context(), russian), err} {
		if !errors.Is(err, model.ErrNoLibrary) {
			t.Errorf("without the library the answer is %v, want ErrNoLibrary", err)
		}
	}
	if d.countFetches("en-ru-uk.tzf") != 0 {
		t.Error("the model was downloaded")
	}
}

func TestTheModelIsClosedAfterItsLastUseAndTheIdleTime(t *testing.T) {
	d := newDevice()
	holder, clock := newHolder(t, d)
	_, endFirst, err := holder.Use(t.Context(), getLanguage(t, "ru"))
	if err != nil {
		t.Fatal(err)
	}
	_, endSecond, err := holder.Use(t.Context(), getLanguage(t, "en"))
	if err != nil {
		t.Fatal(err)
	}
	opened := d.models["/models/en-ru-uk.tzf"]
	endFirst()
	endFirst()
	clock.Advance(time.Hour)
	if opened.IsClosed() {
		t.Fatal("the model was closed in use")
	}
	endSecond()
	clock.Advance(time.Minute)
	if opened.IsClosed() {
		t.Fatal("the model was closed before the idle time")
	}
	clock.Advance(time.Hour)
	for !opened.IsClosed() {
		if t.Context().Err() != nil {
			t.Fatal("the idle model stayed open")
		}
	}
}

func TestAnotherLanguageClosesTheModelOnceItsUseEnds(t *testing.T) {
	d := newDevice()
	holder, _ := newHolder(t, d)
	_, endRussian, err := holder.Use(t.Context(), getLanguage(t, "ru"))
	if err != nil {
		t.Fatal(err)
	}
	russian := d.models["/models/en-ru-uk.tzf"]
	_, endGerman, err := holder.Use(t.Context(), getLanguage(t, "de"))
	if err != nil {
		t.Fatal(err)
	}
	defer endGerman()
	if russian.IsClosed() {
		t.Fatal("the model was closed in use")
	}
	endRussian()
	if !russian.IsClosed() {
		t.Error("the model of the language before stayed open")
	}
}

func TestCloseClosesTheModelAndOpensNoOther(t *testing.T) {
	d := newDevice()
	holder, _ := newHolder(t, d)
	_, end, err := holder.Use(t.Context(), getLanguage(t, "ru"))
	if err != nil {
		t.Fatal(err)
	}
	end()
	holder.Close()
	if !d.models["/models/en-ru-uk.tzf"].IsClosed() {
		t.Error("the model stayed open")
	}
	if _, _, err := holder.Use(t.Context(), getLanguage(t, "de")); err == nil {
		t.Error("a model was opened after Close")
	}
}

func TestWaitingVaultsShareTheDownloadAndDictationWakesThem(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		d := newDevice()
		d.err = errOffline
		files := model.NewFiles(d.FetchFile, clock.System{})
		holder := model.NewHolder(d, files, clock.System{}, func(what string, err error) { t.Errorf("%s: %v", what, err) })
		defer holder.Close()
		spoken := getLanguage(t, "ru")
		resumed := make(chan domain.VaultID, 3)
		resume := func(_ context.Context, vault domain.VaultID) { resumed <- vault }
		for _, vault := range []domain.VaultID{"Lectures", "Lectures", "Interviews"} {
			if files.CheckPending(t.Context(), spoken, vault, resume) {
				t.Fatal("the offline model is ready")
			}
		}
		synctest.Wait()
		if count := d.countFetches(spoken.Model); count != 1 {
			t.Errorf("model downloads while offline: %d", count)
		}
		d.err = nil
		if !files.CheckPending(t.Context(), getLanguage(t, "de"), "Lectures", resume) {
			t.Error("the German model is blocked by the Russian model")
		}
		_, end, err := holder.Use(t.Context(), spoken)
		if err != nil {
			t.Fatal(err)
		}
		end()
		synctest.Wait()
		if len(resumed) != 2 {
			t.Fatalf("vaults resumed before the retry: %d", len(resumed))
		}
		got := []domain.VaultID{<-resumed, <-resumed}
		slices.Sort(got)
		if !slices.Equal(got, []domain.VaultID{"Interviews", "Lectures"}) {
			t.Errorf("vaults resumed: %v", got)
		}
	})
}

func TestClosingStopsRetriesAndCancelsAnUnfinishedDownload(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		d := newDevice()
		d.err = errOffline
		files := model.NewFiles(d.FetchFile, clock.System{})
		resume := func(context.Context, domain.VaultID) { t.Error("resumed after closing") }
		spoken := getLanguage(t, "ru")
		files.CheckPending(t.Context(), spoken, "Lectures", resume)
		synctest.Wait()
		d.err = nil
		german := getLanguage(t, "de")
		d.setMissing(german.Model)
		files.CheckPending(t.Context(), german, "Lectures", resume)
		files.Close()
		<-(clock.System{}).StartTimer(time.Hour)
		if count := d.countFetches(spoken.Model); count != 1 {
			t.Errorf("downloads after closing: %d", count)
		}
	})
}
