package audiosession_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"testing/synctest"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/audiosession"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/audio"
)

const (
	pcm    = "audio/x-raw;format=S16LE;rate=16000;channels=1"
	reader = "md.numen.compute"
)

func startReading(ctx context.Context, t *testing.T, sessions *audiosession.Sessions, id string) (<-chan readResult, <-chan string) {
	t.Helper()
	if err := sessions.Route(id, reader); err != nil {
		t.Fatal(err)
	}
	done, heard := make(chan readResult, 1), make(chan string, 8)
	go func() {
		var result readResult
		result.err = sessions.Read(ctx, reader, id, func(chunk audio.Chunk) error {
			heard <- string(chunk.Data)
			result.chunks = append(result.chunks, string(chunk.Data))
			result.formats = append(result.formats, string(chunk.Format))
			return nil
		})
		done <- result
	}()
	return done, heard
}

type readResult struct {
	chunks  []string
	formats []string
	err     error
}

func write(t *testing.T, sessions *audiosession.Sessions, id string, chunks ...string) {
	t.Helper()
	for _, chunk := range chunks {
		if err := sessions.Write(id, []byte(chunk)); err != nil {
			t.Fatal(err)
		}
	}
}

func TestWriteAndCloseWakeAnIdleReader(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		sessions := audiosession.New()
		id := sessions.Open(pcm)
		done, heard := startReading(t.Context(), t, sessions, id)
		synctest.Wait()
		write(t, sessions, id, "first")
		synctest.Wait()
		if len(heard) != 1 {
			t.Fatal("the reader did not receive the new chunk")
		}
		sessions.Close(id)
		synctest.Wait()
		select {
		case result := <-done:
			if result.err != nil || !slices.Equal(result.chunks, []string{"first"}) {
				t.Fatalf("read %v, %v", result.chunks, result.err)
			}
		default:
			t.Fatal("the reader did not finish after close")
		}
	})
}

func TestChangingTheRouteWakesAnIdleReader(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		sessions := audiosession.New()
		id := sessions.Open(pcm)
		done, _ := startReading(t.Context(), t, sessions, id)
		synctest.Wait()
		if err := sessions.Route(id, "md.numen.connections.openai"); err != nil {
			t.Fatal(err)
		}
		synctest.Wait()
		select {
		case result := <-done:
			if !errors.Is(result.err, audio.ErrNotRouted) {
				t.Fatalf("read after routing: %v", result.err)
			}
		default:
			t.Fatal("the reader did not finish after routing")
		}
	})
}

func TestCloseIsIdempotentForClosedAndUnknownSessions(t *testing.T) {
	sessions := audiosession.New()
	id := sessions.Open(pcm)
	sessions.Close(id)
	sessions.Close(id)
	sessions.Drop(id)
	sessions.Close(id)
}

func TestReadStopsOnTheFirstSendError(t *testing.T) {
	sessions := audiosession.New()
	id := sessions.Open(pcm)
	write(t, sessions, id, "one", "two")
	sessions.Close(id)
	if err := sessions.Route(id, reader); err != nil {
		t.Fatal(err)
	}
	failure := errors.New("send failed")
	var sent []string
	err := sessions.Read(t.Context(), reader, id, func(chunk audio.Chunk) error {
		sent = append(sent, string(chunk.Data))
		return failure
	})
	if !errors.Is(err, failure) || !slices.Equal(sent, []string{"one"}) {
		t.Fatalf("sent %v, %v", sent, err)
	}
}

func TestAnEmptyPluginIDCannotReadAnUnroutedSession(t *testing.T) {
	sessions := audiosession.New()
	id := sessions.Open(pcm)
	sessions.Close(id)
	if err := sessions.Read(t.Context(), "", id, func(audio.Chunk) error { return nil }); !errors.Is(err, audio.ErrNotRouted) {
		t.Fatalf("read with no plugin: %v", err)
	}
}

func TestReadSendsTheChunksFromBeforeAndAfterItsStartUntilTheClose(t *testing.T) {
	sessions := audiosession.New()
	id := sessions.Open(pcm)
	write(t, sessions, id, "buy ")

	reading, _ := startReading(t.Context(), t, sessions, id)
	write(t, sessions, id, "tomatoes")
	sessions.Close(id)
	got := <-reading

	if got.err != nil || !slices.Equal(got.chunks, []string{"buy ", "tomatoes"}) || got.formats[1] != pcm {
		t.Fatalf("read %v, %v", got.chunks, got.err)
	}
}

func TestEachReadAfterTheCloseGetsTheWholeSoundUntilTheSessionIsDropped(t *testing.T) {
	sessions := audiosession.New()
	id := sessions.Open(pcm)
	write(t, sessions, id, "buy ", "tomatoes")
	sessions.Close(id)

	first, _ := startReading(t.Context(), t, sessions, id)
	second, _ := startReading(t.Context(), t, sessions, id)

	for _, reading := range []<-chan readResult{first, second} {
		if got := <-reading; got.err != nil || !slices.Equal(got.chunks, []string{"buy ", "tomatoes"}) {
			t.Fatalf("read %v, %v", got.chunks, got.err)
		}
	}
	sessions.Drop(id)
	if err := sessions.Read(t.Context(), reader, id, func(audio.Chunk) error { return nil }); !errors.Is(err, audio.ErrNoSession) {
		t.Fatalf("a read after the drop: %v, want no session", err)
	}
}

func TestDropEndsAWaitingReaderWithTheChunksItHasNotSent(t *testing.T) {
	sessions := audiosession.New()
	id := sessions.Open(pcm)
	write(t, sessions, id, "buy")
	reading, heard := startReading(t.Context(), t, sessions, id)
	<-heard

	sessions.Drop(id)

	if got := <-reading; got.err != nil || !slices.Equal(got.chunks, []string{"buy"}) {
		t.Fatalf("read %v, %v", got.chunks, got.err)
	}
	if err := sessions.Write(id, []byte("late")); !errors.Is(err, audio.ErrNoSession) {
		t.Fatalf("a write after the drop: %v, want no session", err)
	}
}

func TestWriteToAClosedSessionIsErrNoSession(t *testing.T) {
	sessions := audiosession.New()
	id := sessions.Open(pcm)
	sessions.Close(id)

	if err := sessions.Write(id, []byte("late")); !errors.Is(err, audio.ErrNoSession) {
		t.Fatalf("err = %v, want no session", err)
	}
}

func TestCloseAllEndsAWaitingReaderAndDropsEverySession(t *testing.T) {
	sessions := audiosession.New()
	read := sessions.Open(pcm)
	unread := sessions.Open(pcm)
	write(t, sessions, unread, "never read")
	write(t, sessions, read, "buy")
	reading, heard := startReading(t.Context(), t, sessions, read)
	<-heard

	sessions.CloseAll()

	if got := <-reading; got.err != nil {
		t.Fatalf("read %v, %v", got.chunks, got.err)
	}
	for _, id := range []string{read, unread} {
		if err := sessions.Route(id, reader); !errors.Is(err, audio.ErrNoSession) {
			t.Errorf("%s after CloseAll: %v, want no session", id, err)
		}
	}
}

func TestACanceledReadEndsWithTheErrorOfTheContext(t *testing.T) {
	sessions := audiosession.New()
	id := sessions.Open(pcm)
	ctx, cancel := context.WithCancel(t.Context())

	reading, _ := startReading(ctx, t, sessions, id)
	cancel()

	if got := <-reading; !errors.Is(got.err, context.Canceled) {
		t.Fatalf("err = %v, want canceled", got.err)
	}
}

func TestOnlyThePluginASessionIsRoutedToReadsItAndASessionNotHeldIsNoSession(t *testing.T) {
	sessions := audiosession.New()
	id := sessions.Open(pcm)
	sessions.Close(id)
	if err := sessions.Read(t.Context(), reader, id, func(audio.Chunk) error { return nil }); !errors.Is(err, audio.ErrNotRouted) {
		t.Fatalf("a read of a session routed to none: %v, want not routed", err)
	}
	if err := sessions.Route(id, reader); err != nil {
		t.Fatal(err)
	}

	if err := sessions.Read(t.Context(), reader, id, func(audio.Chunk) error { return nil }); err != nil {
		t.Fatalf("a read of the routed plugin: %v", err)
	}
	if err := sessions.Read(t.Context(), "md.numen.connections.openai", id, func(audio.Chunk) error { return nil }); !errors.Is(err, audio.ErrNotRouted) {
		t.Fatalf("a read of another plugin: %v, want not routed", err)
	}
	if err := sessions.Route("no-such-session", "md.numen.compute"); !errors.Is(err, audio.ErrNoSession) {
		t.Fatalf("err = %v, want no session", err)
	}
}

func TestEachSessionGetsAnIDOfItsOwn(t *testing.T) {
	sessions := audiosession.New()

	if first, second := sessions.Open(pcm), sessions.Open(pcm); first == second || first == "" {
		t.Fatalf("ids %q and %q", first, second)
	}
}

func TestARouteToAnotherPluginEndsTheReadOfThePluginBefore(t *testing.T) {
	sessions := audiosession.New()
	id := sessions.Open(pcm)
	write(t, sessions, id, "buy ")
	reading, heard := startReading(t.Context(), t, sessions, id)
	<-heard

	if err := sessions.Route(id, "md.numen.connections.openai"); err != nil {
		t.Fatal(err)
	}
	write(t, sessions, id, "tomatoes")

	if got := <-reading; !errors.Is(got.err, audio.ErrNotRouted) || !slices.Equal(got.chunks, []string{"buy "}) {
		t.Fatalf("read %v, %v, want the chunks before the route and not routed", got.chunks, got.err)
	}
}

func TestACanceledReadSendsNoMoreChunks(t *testing.T) {
	sessions := audiosession.New()
	id := sessions.Open(pcm)
	write(t, sessions, id, "buy ", "tomatoes")
	sessions.Close(id)
	if err := sessions.Route(id, reader); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	var sent []string

	err := sessions.Read(ctx, reader, id, func(chunk audio.Chunk) error {
		sent = append(sent, string(chunk.Data))
		cancel()
		return nil
	})

	if !errors.Is(err, context.Canceled) || !slices.Equal(sent, []string{"buy "}) {
		t.Fatalf("sent %v, %v, want one chunk and canceled", sent, err)
	}
}

func TestARouteChangedWhileAChunkIsSentEndsTheReadBeforeTheNextChunk(t *testing.T) {
	sessions := audiosession.New()
	id := sessions.Open(pcm)
	write(t, sessions, id, "buy ", "tomatoes")
	sessions.Close(id)
	if err := sessions.Route(id, reader); err != nil {
		t.Fatal(err)
	}
	var sent []string

	err := sessions.Read(t.Context(), reader, id, func(chunk audio.Chunk) error {
		sent = append(sent, string(chunk.Data))
		return sessions.Route(id, "md.numen.connections.openai")
	})

	if !errors.Is(err, audio.ErrNotRouted) || !slices.Equal(sent, []string{"buy "}) {
		t.Fatalf("sent %v, %v, want the first chunk and not routed", sent, err)
	}
}

func TestAReadWithACanceledContextOfAClosedSessionEndsWithTheErrorOfTheContext(t *testing.T) {
	sessions := audiosession.New()
	id := sessions.Open(pcm)
	sessions.Close(id)
	if err := sessions.Route(id, reader); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	if err := sessions.Read(ctx, reader, id, func(audio.Chunk) error { return nil }); !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want canceled", err)
	}
}

func TestAReadCanceledWhileTheLastChunkIsSentEndsWithTheErrorOfTheContext(t *testing.T) {
	sessions := audiosession.New()
	id := sessions.Open(pcm)
	write(t, sessions, id, "buy tomatoes")
	sessions.Close(id)
	if err := sessions.Route(id, reader); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())

	err := sessions.Read(ctx, reader, id, func(audio.Chunk) error { cancel(); return nil })

	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want canceled", err)
	}
}
