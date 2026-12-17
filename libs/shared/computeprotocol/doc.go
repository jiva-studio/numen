// Package computeprotocol is the protocol between Numen and the Compute server: the services of speech,
// embeddings and usage in gen, the version header and the server interceptor that checks it. The Compute
// plugin and the Compute server share it; client is the Go client of the plugin, and computetest is a stand-in
// server for tests without the network.
package computeprotocol
