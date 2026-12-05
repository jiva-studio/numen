// Package modelcalls carries out the operations plugins ask for on the connections in their rows: it asks
// the rows in order, holds a slot of the connection for each call, sets aside a connection that fails, and
// lists the rows a plugin view offers with the values their fields can take.
package modelcalls
