//go:build ios

package core

// Page is the origin from which the platform serves this application's page: the
// default scheme and host of Capacitor on iOS. The core serves on the loopback
// interface, so requests from the page are cross-origin.
const Page = "capacitor://localhost"
