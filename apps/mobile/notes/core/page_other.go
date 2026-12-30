//go:build !ios

package core

// Page is the origin from which the platform serves this application's page:
// `androidScheme` in capacitor.config.ts, with no port. The core serves on the
// loopback interface, so requests from the page are cross-origin.
const Page = "http://localhost"
