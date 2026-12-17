package computeprotocol

// Version is the protocol version this package implements. A server implements one version.
const Version uint32 = 1

// HeaderVersion is the header every request carries the protocol version in.
const HeaderVersion = "Numen-Compute-Protocol"

// SignInPluginID is the plugin id the Compute plugin signs in to Numen Sync under; the session it gets is the
// bearer of every Compute call.
const SignInPluginID = "md.numen.connections.compute"
