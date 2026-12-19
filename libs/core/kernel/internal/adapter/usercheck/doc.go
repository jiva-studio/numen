//go:build (darwin && !ios) || windows

// Package usercheck asks the person at this machine to pass the check of the system: the password or Touch ID
// through LocalAuthentication on macOS, Windows Hello through UserConsentVerifier on Windows. Other systems
// have no such check, and the package is empty there.
package usercheck
