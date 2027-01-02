// Package environment reads the variables that override the addresses of Numen Account.
package environment

import "os"

// GetFeedbackServer returns the address of NUMEN_FEEDBACK_SERVER, or fallback when it is not set.
func GetFeedbackServer(fallback string) string {
	if address := os.Getenv("NUMEN_FEEDBACK_SERVER"); address != "" {
		return address
	}
	return fallback
}
