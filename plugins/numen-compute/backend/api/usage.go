package api

// Service is the name of the service of the plugin.
const Service = "md.numen.compute"

// MethodGetUsage is the method that reads how much of the monthly allowance of the account is used.
const MethodGetUsage = "GetUsage"

// GetUsageRequest asks for the usage of the account of this device.
type GetUsageRequest struct{}

// GetUsageResponse is the used part of the monthly allowance in whole percent, 0 to 100, and the RFC 3339 time it
// resets.
type GetUsageResponse struct {
	Percent  int    `json:"percent"`
	ResetsAt string `json:"resetsAt"`
}
