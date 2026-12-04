package transport

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"connectrpc.com/connect"

	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
	"github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1/numenv1connect"

	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
)

const pingTimeout = 3 * time.Second

// CheckPluginProtocol pings a started plugin and returns manifest.ErrUnsupportedProtocol when the protocol
// it reports differs from the one its manifest declares or from manifest.ProtocolVersion.
func CheckPluginProtocol(ctx context.Context, httpClient *http.Client, m manifest.Manifest, endpoint Endpoint) error {
	client := numenv1connect.NewPluginLifecycleServiceClient(
		httpClient,
		GetBaseURL(endpoint),
		connect.WithInterceptors(CreateAuthInterceptor(endpoint.Token)),
	)
	pingCtx, cancel := context.WithTimeout(ctx, pingTimeout)
	defer cancel()
	resp, err := client.Ping(pingCtx, connect.NewRequest(&v1.PingRequest{}))
	if err != nil {
		return fmt.Errorf("ping plugin %s: %w", m.ID, err)
	}
	reported := int(resp.Msg.GetProtocol())
	if declared := m.Protocol.GetVersion(); reported != declared {
		return fmt.Errorf("%w: plugin %s uses protocol %d, its manifest declares %d",
			manifest.ErrUnsupportedProtocol, m.ID, reported, declared)
	}
	if !manifest.IsProtocolCompatible(int(m.Protocol), manifest.ProtocolVersion) {
		return fmt.Errorf("%w: plugin %s uses protocol %d, this host uses %d",
			manifest.ErrUnsupportedProtocol, m.ID, reported, manifest.ProtocolVersion)
	}
	return nil
}
