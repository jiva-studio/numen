package api

const (
	// MethodGetPermission is the method that reads whether the person allowed sending data to AI companies.
	MethodGetPermission = "GetPermission"
	// MethodSetPermission is the method that takes the decision of the person.
	MethodSetPermission = "SetPermission"
)

// GetPermissionRequest asks for the decision kept on this device.
type GetPermissionRequest struct{}

// GetPermissionResponse is the decision: "undecided", "allowed" or "off".
type GetPermissionResponse struct {
	State string `json:"state"`
}

// SetPermissionRequest is the decision to take: "allowed" or "off".
type SetPermissionRequest struct {
	State string `json:"state"`
}

// SetPermissionResponse is sent once the decision holds: from then on a request is sent or stopped by it.
type SetPermissionResponse struct{}
