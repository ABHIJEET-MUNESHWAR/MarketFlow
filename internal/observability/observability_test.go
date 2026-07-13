package observability

import (
	"testing"

	"github.com/prometheus/client_golang/prometheus"
)

func TestNewLoggerAllLevels(t *testing.T) {
	for _, lvl := range []string{"debug", "info", "warn", "error", "unknown"} {
		if NewLogger(lvl) == nil {
			t.Fatalf("nil logger for %q", lvl)
		}
	}
}

func TestNewMetricsRegisters(t *testing.T) {
	reg := prometheus.NewRegistry()
	m := NewMetrics(reg)
	m.TradesIngested.Inc()
	m.Instructions.WithLabelValues("SETTLED").Inc()
	m.Settled.Inc()
	m.Failed.Inc()
	m.GraphQLRequests.WithLabelValues("runSettlement", "ok").Inc()
	m.BatchLatency.Observe(0.05)
	mfs, err := reg.Gather()
	if err != nil || len(mfs) == 0 {
		t.Fatalf("gather: %v families=%d", err, len(mfs))
	}
}
