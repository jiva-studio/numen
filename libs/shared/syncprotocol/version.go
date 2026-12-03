package syncprotocol

// Version is the protocol version this package implements. A server implements one version.
const Version uint32 = 2

// HeaderVersion is the header every request carries the protocol version in.
const HeaderVersion = "Numen-Sync-Protocol"

// HeaderRequestID is the header the sync server names each call in, as its log does.
const HeaderRequestID = "X-Request-ID"

// HeaderRetryAfter is the header in which the sync server names, in seconds, how long to wait before the next call.
const HeaderRetryAfter = "Retry-After"

// SignInPluginID is the plugin id a sign-in message is signed under.
const SignInPluginID = "md.numen.tools.sync"
