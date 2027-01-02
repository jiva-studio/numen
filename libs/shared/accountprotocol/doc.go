// Package accountprotocol is the protocol between a device and the account server: the bytes a device signs to sign in,
// to read the chain of its account and to delete it, the checks a client makes, the errors of the server and the version
// header with its two interceptors. It holds values only, so a use case may import it; the clients of the sign-in,
// account, link, subscription and feedback services are in the package client.
//
// The plugins that sign in and the servers share it.
package accountprotocol
