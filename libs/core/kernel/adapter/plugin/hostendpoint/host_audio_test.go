package hostendpoint

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"testing"

	"connectrpc.com/connect"

	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
	"github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1/numenv1connect"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/audiosession"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/audio"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/transport"
	audiousecase "github.com/jiva-studio/numen/libs/core/kernel/usecase/audio"
	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
)

const pcm = "audio/x-raw;format=S16LE;rate=16000;channels=1"

func openAudioHost(t *testing.T) (*audiosession.Sessions, func(token string) numenv1connect.HostAudioServiceClient) {
	t.Helper()
	sessions := audiosession.New()
	fakeCallers := newCallers()
	fakeCallers.confined, fakeCallers.granted = true, []string{manifest.PermissionAudioRead}
	fakeCallers.audio = audiousecase.NewSessions(sessions, sessions)
	endpoint, err := Open(t.Context(), Address, fakeCallers.asCallers(), AccountCalls{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := endpoint.Close(context.WithoutCancel(t.Context())); err != nil {
			t.Error(err)
		}
	})
	return sessions, func(token string) numenv1connect.HostAudioServiceClient {
		return numenv1connect.NewHostAudioServiceClient(http.DefaultClient, fmt.Sprintf("http://127.0.0.1:%d", endpoint.GetPort()),
			connect.WithInterceptors(transport.CreateAuthInterceptor(token)))
	}
}

func readAudio(t *testing.T, client numenv1connect.HostAudioServiceClient, id string) ([]string, error) {
	t.Helper()
	stream, err := client.ReadAudio(t.Context(), connect.NewRequest(&v1.ReadAudioRequest{SourceId: id}))
	if err != nil {
		return nil, err
	}
	defer func() {
		if err := stream.Close(); err != nil {
			t.Error(err)
		}
	}()
	var chunks []string
	for stream.Receive() {
		if stream.Msg().GetFormat() != pcm {
			t.Errorf("format = %q", stream.Msg().GetFormat())
		}
		chunks = append(chunks, string(stream.Msg().GetChunk()))
	}
	return chunks, stream.Err()
}

type audioReadError struct{ err error }

func (a audioReadError) ExecuteRead(context.Context, string, string, func(audio.Chunk) error) error {
	return a.err
}

func TestAudioAuthenticationAvailabilityAndCancellation(t *testing.T) {
	fake := newCallers()
	endpoint := &audioEndpoint{endpoint: &Endpoint{callers: fake.asCallers()}}
	req := connect.NewRequest(&v1.ReadAudioRequest{})
	if err := endpoint.ReadAudio(t.Context(), req, nil); connect.CodeOf(err) != connect.CodeUnauthenticated {
		t.Errorf("no token: %v, want unauthenticated", err)
	}
	authorizeAsA(req)
	if err := endpoint.ReadAudio(t.Context(), req, nil); connect.CodeOf(err) != connect.CodeUnavailable {
		t.Errorf("no audio service: %v, want unavailable", err)
	}
	failure := errors.New("read failure")
	fake.audio = audioReadError{err: failure}
	if err := endpoint.ReadAudio(t.Context(), req, nil); !errors.Is(err, failure) {
		t.Errorf("audio: %v, want read failure", err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := endpoint.ReadAudio(ctx, req, nil); connect.CodeOf(err) != connect.CodeCanceled {
		t.Errorf("canceled read: %v, want canceled", err)
	}
}

func TestThePluginASessionIsRoutedToReadsItsChunksUntilItCloses(t *testing.T) {
	sessions, newClient := openAudioHost(t)
	id := sessions.Open(pcm)
	if err := sessions.Route(id, "md.numen.a"); err != nil {
		t.Fatal(err)
	}
	for _, chunk := range []string{"buy ", "tomatoes"} {
		if err := sessions.Write(id, []byte(chunk)); err != nil {
			t.Fatal(err)
		}
	}
	sessions.Close(id)

	chunks, err := readAudio(t, newClient("token-a"), id)

	if err != nil {
		t.Fatal(err)
	}
	if len(chunks) != 2 || chunks[0] != "buy " || chunks[1] != "tomatoes" {
		t.Fatalf("chunks = %q", chunks)
	}
}

func TestReadAudioIsRefusedToAPluginWithoutThePermission(t *testing.T) {
	sessions, newClient := openAudioHost(t)
	id := sessions.Open(pcm)
	if err := sessions.Route(id, "md.numen.b"); err != nil {
		t.Fatal(err)
	}

	_, err := readAudio(t, newClient("token-b"), id)

	if connect.CodeOf(err) != connect.CodePermissionDenied {
		t.Fatalf("err = %v, want permission denied", err)
	}
}

func TestReadAudioIsRefusedToAPluginTheSessionIsNotRoutedTo(t *testing.T) {
	sessions, newClient := openAudioHost(t)
	id := sessions.Open(pcm)
	if err := sessions.Route(id, "md.numen.a"); err != nil {
		t.Fatal(err)
	}
	unrouted := sessions.Open(pcm)

	for _, one := range []struct{ token, id string }{{"token-c", id}, {"token-a", unrouted}} {
		if _, err := readAudio(t, newClient(one.token), one.id); connect.CodeOf(err) != connect.CodePermissionDenied {
			t.Errorf("%s reading %s: err = %v, want permission denied", one.token, one.id, err)
		}
	}
}

func TestReadAudioOfASessionThatIsNotOpenIsNotFound(t *testing.T) {
	_, newClient := openAudioHost(t)

	_, err := readAudio(t, newClient("token-a"), "no-such-session")

	if connect.CodeOf(err) != connect.CodeNotFound {
		t.Fatalf("err = %v, want not found", err)
	}
}
