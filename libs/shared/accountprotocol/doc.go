// Package accountprotocol is the protocol between a device and the account server: the schema of its services, the
// bytes a device signs to sign in and to read the chain of its account, the address the server normalizes, and the
// version header with the interceptor that checks it on the server.
//
// The plugins that sign in and the servers share it.
package accountprotocol
