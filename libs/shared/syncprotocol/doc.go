// Package syncprotocol is the protocol between Numen Sync and the sync server: the bytes a device signs to commit a
// revision, to append a catalog entry, to append a share log entry and to delete a vault, the checks a client makes and
// the errors of the sync server. It holds values only, so a use case may import it; the clients of the catalog, revision,
// blob, restore, share and watch services are in the package client. The sign-in, the version header, the bearer and the
// errors both servers send are in accountprotocol.
//
// The plugin and the sync server share it.
package syncprotocol
