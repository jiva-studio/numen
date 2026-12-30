package process

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"strconv"
	"sync"
	"time"

	"connectrpc.com/connect"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/hostcall"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/internal/transport"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/performance"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/server"
	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
	"github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1/numenv1connect"
)

// ModelSessions tracks the execution providers of the model stages open in one plugin process.
type ModelSessions struct {
	mu       sync.Mutex
	counts   map[modelProvider]int
	retry    *time.Timer
	revision uint64
	isClosed bool
	server   *server.Server
	report   func(string, error)
}

type modelProvider struct{ stage, title string }

// NewModelSessions returns the model stages of the process served at endpoint.
func NewModelSessions(s *server.Server, report func(string, error)) *ModelSessions {
	m := &ModelSessions{counts: make(map[modelProvider]int), server: s, report: report}
	s.AddCloser(m.close)
	return m
}

// Track adds the stages of one successfully opened model; stages holds, by the key of the
// name of the stage in the locale files of the plugin, the text that names its execution provider to a person. The returned function removes them on close.
func (m *ModelSessions) Track(ctx context.Context, stages map[string]string) func() {
	rows := make([]modelProvider, 0, len(stages))
	for stage, title := range stages {
		rows = append(rows, modelProvider{stage: stage, title: title})
	}
	reportCtx := context.WithoutCancel(ctx)
	m.update(reportCtx, rows, 1)
	return sync.OnceFunc(func() { m.update(reportCtx, rows, -1) })
}

func (m *ModelSessions) update(ctx context.Context, rows []modelProvider, delta int) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.isClosed {
		return
	}
	changed := false
	for _, row := range rows {
		count := m.counts[row]
		next := count + delta
		if count == 0 || next == 0 {
			changed = true
		}
		if next == 0 {
			delete(m.counts, row)
		} else {
			m.counts[row] = next
		}
	}
	if changed {
		m.revision++
		m.publishLocked(ctx)
	}
}

const (
	reportTimeout = 2 * time.Second
	retryInterval = time.Second
)

func (m *ModelSessions) close() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.isClosed = true
	if m.retry != nil {
		m.retry.Stop()
	}
	return nil
}

func (m *ModelSessions) retryReport(ctx context.Context) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.isClosed {
		m.publishLocked(ctx)
	}
}

func (m *ModelSessions) publishLocked(ctx context.Context) {
	if m.retry != nil {
		m.retry.Stop()
		m.retry = nil
	}
	if err := m.publish(ctx); err != nil {
		m.report("report the execution providers of open models", err)
		if errors.Is(err, hostcall.ErrNoHost) {
			return
		}
		switch connect.CodeOf(err) {
		case connect.CodeUnknown, connect.CodeDeadlineExceeded, connect.CodeUnavailable, connect.CodeResourceExhausted:
			m.retry = time.AfterFunc(retryInterval, func() { m.retryReport(ctx) })
		default:
			return
		}
	}
}

func (m *ModelSessions) publish(ctx context.Context) error {
	endpoint, err := m.server.GetHostEndpoint()
	if err != nil {
		return err
	}
	rows := make([]*v1.ProcessDetail, 0, len(m.counts))
	for row := range m.counts {
		rows = append(rows, &v1.ProcessDetail{Label: row.stage, Value: row.title})
	}
	slices.SortFunc(rows, func(a, b *v1.ProcessDetail) int {
		if a.GetLabel() != b.GetLabel() {
			return cmp.Compare(a.GetLabel(), b.GetLabel())
		}
		return cmp.Compare(a.GetValue(), b.GetValue())
	})
	rpc := numenv1connect.NewHostProcessServiceClient(transport.GetHTTPClient(), endpoint.BaseURL, transport.BuildOptions(endpoint)...)
	ctx, cancel := context.WithTimeout(ctx, reportTimeout)
	defer cancel()
	_, err = rpc.ReportDetails(ctx, connect.NewRequest(&v1.ReportDetailsRequest{Details: rows, Revision: m.revision}))
	return err
}

// GetCompute reads the host policy in force when a model opens.
func (m *ModelSessions) GetCompute() performance.Compute {
	config := m.server.Lifecycle().AllConfigs()
	threads, err := strconv.Atoi(config[performance.ThreadsKey])
	if err != nil || threads < 0 {
		threads = 0
	}
	return performance.Compute{Provider: config[performance.ProviderKey], ThreadLimit: threads}
}
