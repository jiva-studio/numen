// Package netaddr classifies the host of an address: this computer, a private
// network, or a cloud metadata endpoint.
//
// Every function reads a host as a URL gives it or as an address gives it: any
// case, in square brackets or not, with a trailing dot, with an IPv6 zone, and
// an IPv4 address in its IPv6-mapped form is the IPv4 address.
package netaddr
