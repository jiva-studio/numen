package api

const (
	MethodGetRetention     = "GetRetention"
	MethodPreviewRetention = "PreviewRetention"
	MethodConfirmRetention = "ConfirmRetention"
	MethodRefreshRetention = "RefreshRetention"
)

type RetentionSetting struct {
	Unit  string `json:"unit"`
	Count int    `json:"count"`
}

type PreviewRetentionResponse struct {
	Token         string `json:"token"`
	AffectedCount int    `json:"affectedCount"`
}

type ConfirmRetentionRequest struct {
	Token string `json:"token"`
}
