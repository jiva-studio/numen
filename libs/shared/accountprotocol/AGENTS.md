# libs/shared/accountprotocol

The protocol between a device and the account server: sign-in, the device chain of the account, device linking, the subscription and feedback. The plugins that sign in and the account server share it. Where a shared library goes is the skill [`nm-place-library`](../../../.agents/skills/nm-place-library/SKILL.md) and `architecture.md` §11 (e).

## Which server serves what

The account server (`https://account.numen.md`) serves `SignInService`, `AccountService`, `LinkService` and `SubscriptionService` of `numen.account.v1`. `FeedbackService` is a service of its own: its client takes the address of the server that serves it, which need not be the account server. The sync server serves the services of `numen.sync.v1` in `libs/shared/syncprotocol`: catalog, revisions, blobs, restore epochs, shares and watch. A session token opened at the account server is the bearer of the sync server and of the Compute server.

The Go services of the account server import this module only. The Go services of the sync server import `syncprotocol`, and this module for the version interceptor, the bearer and the error details both servers send.

## Which sign-in may make which call

A sign-in names the plugin it is signed under (`identity.SignForPlugin`). A session of a sign-in under `AccountPluginID` (Numen Account) may make every call. A session of any other sign-in, such as Numen Sync or Numen Compute, may call `GetSubscription`, `GetEntitlements` and `GetAccountChain` only; the account server answers its other calls with `PERMISSION_DENIED`, read as `ErrWriteNotAllowed`. A client takes that refusal as an error of the call: the session lives on and it does not sign in again. `GetAccountChainByRoot` and the link relay need no session. The delete challenge of the account and the chain read by the recovery key are signed under `AccountPluginID`.

## A leaf

The module requires `connectrpc.com/connect`, `google.golang.org/protobuf`, `golang.org/x/net` (for the public suffix list of `CheckPaymentAddress`) and `libs/shared/netaddr`. The `go/shared-leaf` check fails on a requirement of a module outside `libs/shared`.

## Generated code is never edited

`gen/` comes from `buf generate` over `proto/`, and `make generate-check` fails on a tree whose generated code is out of date with the schema. The Go and Connect-Go plugins only: no TypeScript has a consumer.

## One version, no compatibility layer

`Version` is the one protocol version of the account server and of the sync server. Every request carries it in `Numen-Sync-Protocol`, set by `NewVersionInterceptor` on the client and checked by `NewVersionHandlerInterceptor` on the server. A mismatch is `FAILED_PRECONDITION` with an `UpdateRequired` detail and `ErrUpdateRequired` on the client.

## A deleted account

From the deletion request of an account until 12 months after the server erased it, the account server refuses a sign-in to it with `UNAUTHENTICATED` and the detail `AccountDeleted`, read as `ErrAccountDeleted`, so a device that was away during the deletion opens no new account by itself. A sign-in with `reopen_deleted_account` after the erasure opens a new account and ends the refusals. A client sets the field only after an action of the person that uses the account again and after a restore from the recovery words, never for a sign-in it makes on its own.

`GetAccountChainByRoot` answers `is_deleted` for the same time, with `found` false.

## Error details live in one package

A Connect error detail is decoded by its full message name, so each detail both servers send is declared here only: `UpdateRequired`, `RateLimited`, `ChainStale`, `RevokeBoundaryStale`, `DeviceRevoked`, `AccountDeleted` and `AccountRestricted`. `ReadError` maps them, and a limit that names a wait in `Retry-After`, to the errors of the package; each mapped refusal keeps the Connect error with the `X-Request-Id` the server logged the call under. `ReadAccountError` adds `AccountRestrictedError` and `ErrWriteNotAllowed` for the account service, and `ReadSubscriptionError`, `ReadChangePlanError`, `ReadResumeError` and `ReadLinkError` the refusals of the subscription service. `client.BusyTransport` reads a 429 or 503 with a `Retry-After` as `RateLimitedError`.

## What is signed

`GetSignInMessage` is the frozen byte layout of a sign-in. The core signs it under `numen/v1/plugin-sign/<plugin id>` (`identity.SignForPlugin`), and the server builds the same bytes from its own record of the challenge. A change to the layout is a change of `Version`. `GetAccountDeleteMessage` is the same layout under the label `numen-sync/account-delete/v1`, signed by the device key under the plugin domain. `GetChainReadMessage` is the same layout under the label `numen-sync/chain-read/v1`, signed by the recovery key under `numen/v1/recovery-sign/<plugin id>` and a zero byte (`identity.SignForRecovery`; the server checks it with `identity.VerifyForRecovery` under the id of a plugin it accepts), to read the chain of an account. The labels keep their `numen-sync` names: they are bytes the servers verify. `CheckChallenge` is what a client runs before it signs: the audience is the address it dialed and the expiry is near its own clock.

## Clients

The package `client` holds the clients: `NewSignInClient`, `NewAccountClient`, `NewLinkClient`, `NewSubscriptionClient` and `NewFeedbackClient`. The account and subscription clients apply the version interceptor and `NewBearerInterceptor`, which reads the session token again for each request and sends none over plain http to a host that is not loopback. `SignInClient.GetChallengeWithMessage` runs the checks of `GetChallenge` and builds the message with a layout of another protocol, such as the vault deletion of `syncprotocol`, whose call goes to another server. `signintest` is a sign-in service for the tests of a client that signs in.

`AccountService.ExportAccount` is a server stream of `ExportAccountResponse{data}`, each chunk at most `MaxExportChunk` (256 KiB) and free to end inside a JSON token; the chunks in stream order concatenate to one JSON document. `AccountClient.ExportAccount` joins them and returns the bytes. An error after the first chunk fails the read; no partial document is returned.

## Removing a device

`EndDeviceSessions` ends the sessions of a device at once and refuses its sign-ins, before the signed revoke is in the chain. `GetRevokeBoundaries` returns the stored head of each log of the account that holds an entry of the device: the boundaries its revoke records (`identity.LogPosition`). The log id of the catalog is `0x01`; the id of a share log is `0x02` followed by the share root id. `AppendChain` refuses a revoke whose boundaries are not the stored heads with `FAILED_PRECONDITION` and a `RevokeBoundaryStale` detail, read as `ErrRevokeBoundaryStale`.

## Backup of the identity

`MarkBackedUp` records that the identity of the account is backed up; `GetAccount` returns the time of that record to every device of the account, zero while there is none.

## A retried change of the subscription acts once

`CreateCheckout`, `ChangePlan`, `UnlinkSubscription` and `ResumeSubscription` carry a `request_id` that names one action of the person: the client makes it at random for the action and sends it again on every retry of that action, so a retry after a lost answer gets the outcome of the first call. `CheckRequestID` is the shape both sides check: 1 to `MaxRequestID` (64) bytes of ASCII letters, digits, `-` and `_`.

`PrepareStorePurchase`, `ReportStorePurchase` and `RestoreStorePurchase` carry no `request_id`. `PrepareStorePurchase` returns the same id for the account each time and buys nothing, and `purchase_token` names the purchase in the other two.

## Feedback

`SendFeedback` stores what a person chose to tell about the app. It carries no session, so the item names no account, and a client sends nothing before the person confirms. The topic is a free string: a new place in the app that asks for feedback needs no change here. The id has the shape `CheckRequestID` checks and stays the same on a retry, so a retry after a lost answer stores nothing twice. The limits are the `MaxFeedback` constants in `limits.go`; the client keeps an item within them, and the server refuses one over them.
