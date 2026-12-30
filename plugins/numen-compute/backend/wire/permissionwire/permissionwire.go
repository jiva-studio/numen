// Package permissionwire answers the methods of the plugin that read and take the permission of the person to send
// content to AI companies.
package permissionwire

import (
	"context"
	"errors"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/server"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/api"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/domain/permission"
	gate "github.com/jiva-studio/numen/plugins/numen-compute/backend/usecase/permission"
)

// Permission answers GetPermission and SetPermission.
type Permission struct {
	gate       *gate.Gate
	logFailure func(what string, err error)
}

// New returns the methods over the gate. It gives logFailure the error of each decision that was not kept.
func New(gate *gate.Gate, logFailure func(what string, err error)) *Permission {
	return &Permission{gate: gate, logFailure: logFailure}
}

// Mount registers the methods. An invalid name is the error of service.
func (p *Permission) Mount(service *server.API) {
	server.Handle(service, api.MethodGetPermission, p.getPermission)
	server.Handle(service, api.MethodSetPermission, p.setPermission)
}

func (p *Permission) getPermission(context.Context, api.GetPermissionRequest) (api.GetPermissionResponse, error) {
	return api.GetPermissionResponse{State: string(p.gate.GetState())}, nil
}

func (p *Permission) setPermission(_ context.Context, request api.SetPermissionRequest) (api.SetPermissionResponse, error) {
	err := p.gate.SetState(permission.State(request.State))
	if errors.Is(err, permission.ErrNotADecision) {
		return api.SetPermissionResponse{}, server.NewAPIError(server.CodeInvalidArgument, "permission.notSaved")
	}
	if err != nil {
		p.logFailure("keep the permission", err)
		return api.SetPermissionResponse{}, server.NewAPIError(server.CodeUnavailable, "permission.notSaved")
	}
	return api.SetPermissionResponse{}, nil
}
