package accountprotocol

// Version is the protocol version this package implements. The account server and the sync server implement one
// version, the same.
const Version uint32 = 2

// HeaderVersion is the header every request carries the protocol version in.
const HeaderVersion = "Numen-Sync-Protocol"

// HeaderRequestID is the header the server names each call in, as its log does.
const HeaderRequestID = "X-Request-ID"

// HeaderRetryAfter is the header in which the server names, in seconds, how long to wait before the next call.
const HeaderRetryAfter = "Retry-After"

// HeaderDeletionState is the header in which the server answers "pending" to a DeleteAccount it recorded and finishes by itself.
const HeaderDeletionState = "Numen-Deletion-State"

// SignInPluginID is the plugin id of Numen Sync, which its sign-in messages are signed under.
const SignInPluginID = "md.numen.tools.sync"

// AccountPluginID is the plugin id of Numen Account. Only a session of a sign-in signed under it may make the account
// calls other than GetSubscription, GetEntitlements and GetAccountChain.
const AccountPluginID = "md.numen.account"
