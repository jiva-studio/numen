package bind

import (
	"net/http"
	"slices"
	"strings"

	"github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1/numenv1connect"
)

// phoneIdentityCalls are the calls of IdentityService the page of the phone makes. The kit, the link, the devices and
// the deletion of the identity are not served on the phone.
var phoneIdentityCalls = []string{
	numenv1connect.IdentityServiceGetIdentityProcedure,
	numenv1connect.IdentityServiceGenerateRecoveryWordsProcedure,
	numenv1connect.IdentityServiceCreateIdentityProcedure,
	numenv1connect.IdentityServiceStartRestoreProcedure,
}

// refuseIdentityCalls answers 404 to a call of IdentityService outside phoneIdentityCalls, as to a service that is not
// mounted, and passes every other request to next.
func refuseIdentityCalls(next http.Handler) http.Handler {
	prefix := "/" + numenv1connect.IdentityServiceName + "/"
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, prefix) && !slices.Contains(phoneIdentityCalls, r.URL.Path) {
			http.NotFound(w, r)
			return
		}
		next.ServeHTTP(w, r)
	})
}
