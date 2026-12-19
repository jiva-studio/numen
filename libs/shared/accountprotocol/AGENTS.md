# libs/shared/accountprotocol

The protocol between a device and the account server: sign-in, the device chain of the account, device linking and the subscription. The plugins that sign in and the account server share it. Where a shared library goes is the skill [`nm-place-library`](../../../.agents/skills/nm-place-library/SKILL.md) and `architecture.md` §11 (e).

## Which server serves what

The account server (`https://account.numen.md`) serves `SignInService`, `AccountService`, `LinkService` and `SubscriptionService` of `numen.account.v1`. The sync server serves the services of `numen.sync.v1` in `libs/shared/syncprotocol`: catalog, revisions, blobs, restore epochs, shares and watch. A session token opened at the account server is the bearer of the sync server and of the Compute server.

## Which sign-in may make which call

A sign-in names the plugin it is signed under (`identity.SignForPlugin`). A session of a sign-in under `AccountPluginID` (Numen Account) may make every call. A session of any other sign-in, such as Numen Sync or Numen Compute, may call `GetSubscription`, `GetEntitlements` and `GetAccountChain` only; the account server answers its other calls with `PERMISSION_DENIED`. `GetAccountChainByRoot` and the link relay need no session.

## A leaf

The module requires `connectrpc.com/connect`, `google.golang.org/protobuf` and `libs/shared/netaddr`. The `go/shared-leaf` check fails on a requirement of a module outside `libs/shared`.

## Generated code is never edited

`gen/` comes from `buf generate` over `proto/`, and `make generate-check` fails on a tree whose generated code is out of date with the schema. The Go and Connect-Go plugins only: no TypeScript has a consumer.

## One version, no compatibility layer

`Version` is the one protocol version of the account server and of the sync server. Every request carries it in `Numen-Sync-Protocol`, checked by `NewVersionHandlerInterceptor` on the server. A mismatch is `FAILED_PRECONDITION` with an `UpdateRequired` detail that names the version of the server.

## Error details live in one package

A Connect error detail is decoded by its full message name, so each detail the servers send is declared in the schema here only: `UpdateRequired`, `RateLimited`, `ChainStale`, `RevokeBoundaryStale`, `DeviceRevoked` and `AccountRestricted`.

## What is signed

`GetSignInMessage` is the frozen byte layout of a sign-in. The core signs it under `numen/v1/plugin-sign/<plugin id>` (`identity.SignForPlugin`), and the server builds the same bytes from its own record of the challenge. A change to the layout is a change of `Version`. `GetChainReadMessage` is the same layout under the label `numen-sync/chain-read/v1`, signed by the recovery key under `numen/v1/recovery-sign/<plugin id>` and a zero byte (`identity.SignForRecovery`; the server checks it with `identity.VerifyForRecovery` under the id of a plugin it accepts), to read the chain of an account. The labels keep their `numen-sync` names: they are bytes the servers verify.

## Export of an account

`AccountService.ExportAccount` is a server stream of `ExportAccountResponse{data}`, each chunk at most `MaxExportChunk` (256 KiB) and free to end inside a JSON token; the chunks in stream order concatenate to one JSON document.

## Removing a device

`EndDeviceSessions` ends the sessions of a device at once and refuses its sign-ins, before the signed revoke is in the chain. `GetRevokeBoundaries` returns the stored head of each log of the account that holds an entry of the device: the boundaries its revoke records (`identity.LogPosition`). The log id of the catalog is `0x01`; the id of a share log is `0x02` followed by the share root id. `AppendChain` refuses a revoke whose boundaries are not the stored heads with `FAILED_PRECONDITION` and a `RevokeBoundaryStale` detail.

## Backup of the identity

`MarkBackedUp` records that the identity of the account is backed up; `GetAccount` returns the time of that record to every device of the account, zero while there is none.

## A retried change of the subscription acts once

`CreateCheckout`, `ChangePlan`, `UnlinkSubscription` and `ResumeSubscription` carry a `request_id` that names one action of the person: the client makes it at random for the action and sends it again on every retry of that action, so a retry after a lost answer gets the outcome of the first call.
