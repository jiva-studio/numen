package core

import (
	"net/http"
	"strings"

	"github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1/numenv1connect"
)

func isPhoneIdentityCall(path string) bool {
	switch path {
	case numenv1connect.IdentityServiceGetIdentityProcedure,
		numenv1connect.IdentityServiceGenerateRecoveryWordsProcedure,
		numenv1connect.IdentityServiceCreateIdentityProcedure,
		numenv1connect.IdentityServiceStartRestoreProcedure,
		numenv1connect.IdentityServiceGetRecoveryWordsProcedure,
		numenv1connect.IdentityServiceConfirmRecoveryWordsProcedure,
		numenv1connect.IdentityServiceStartLinkProcedure,
		numenv1connect.IdentityServiceGetLinkProcedure,
		numenv1connect.IdentityServiceDecideLinkProcedure,
		numenv1connect.IdentityServiceConfirmJoinProcedure,
		numenv1connect.IdentityServiceCancelLinkProcedure,
		numenv1connect.IdentityServiceListDevicesProcedure,
		numenv1connect.IdentityServiceRevokeDeviceProcedure,
		numenv1connect.IdentityServiceDeleteIdentityProcedure:
		return true
	}
	return false
}

func refuseIdentityCalls(next http.Handler) http.Handler {
	prefix := "/" + numenv1connect.IdentityServiceName + "/"
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, prefix) && !isPhoneIdentityCall(r.URL.Path) {
			http.NotFound(w, r)
			return
		}
		next.ServeHTTP(w, r)
	})
}
