# libs/shared/computeprotocol

The protocol between Numen and the Compute server, shared by the Compute plugin and by the server. Where a shared library goes is the skill [`nm-place-library`](../../../.agents/skills/nm-place-library/SKILL.md) and `architecture.md` §11 (e).

## A leaf

The module requires `connectrpc.com/connect` and `google.golang.org/protobuf` and no module of this repository. The `go/shared-leaf` check fails on a requirement of a module outside `libs/shared`.

## Generated code is never edited

`gen/` comes from `buf generate` over `proto/`, and `make generate-check` fails on a tree whose generated code is out of date with the schema. The Go and Connect-Go plugins only: no TypeScript has a consumer.

## The wire grows with its consumer

The services are speech (`TranscribeFile`), embeddings (`EmbedTexts`) and usage (`ReadUsage`). A service, a field or a Go function comes with the first code that calls it: chat with the phone agent, the stream with streaming transcription, `TranscribeFile` in the client with the transcription of recordings, `ReadUsage` in the client with the usage in the settings of the plugin.

## One version, no compatibility layer

`Version` is the one protocol version this code implements. Every request carries it in `Numen-Compute-Protocol`, checked by `NewVersionHandlerInterceptor` on the server: another version, or none, is `FAILED_PRECONDITION` with an `UpdateRequired` detail. A change to a message that an older client reads wrongly raises `Version`; nothing negotiates and nothing converts.

## Session and limits

The bearer of every call is a session of Numen Sync that the Compute plugin signs in for under `SignInPluginID`. A call without a live session is `UNAUTHENTICATED`. A call over a limit of the account is `RESOURCE_EXHAUSTED` with a `LimitReached` detail that names the metric and when the limit allows the call again, and spends nothing. `request_id` names one call, so a retry is counted once.

## The stand-in

`computetest.NewServer` is a Compute server for tests without the network: it checks the version and the bearer, counts use against limits that `SetLimit` changes and a retried `request_id` once, answers `TranscribeFile` with the segments of `SetTranscript` and `EmbedTexts` with unit vectors made from the SHA-256 of each text, of the model and width of `SetModel`. `SetToken` ends the session it accepted, and `ListEmbedRequests` shows what reached it. It grows with the wire.

## The client

`client.NewClient` is the Go client the Compute plugin calls the server with. It sends the version header on every call and the session token of the caller as the bearer, and reads a refusal into `ErrUnauthenticated`, `ErrUpdateRequired`, `ErrUnreachable` or a `*LimitReachedError` that names the metric and until when.
