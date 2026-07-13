package observability

import "github.com/prometheus/client_golang/prometheus"

// Metrics holds the Prometheus instruments for MarketFlow.
type Metrics struct {
	TradesIngested  prometheus.Counter
	Instructions    *prometheus.CounterVec
	Settled         prometheus.Counter
	Failed          prometheus.Counter
	GraphQLRequests *prometheus.CounterVec
	BatchLatency    prometheus.Histogram
}

// NewMetrics registers and returns the service metrics on reg.
func NewMetrics(reg prometheus.Registerer) *Metrics {
	m := &Metrics{
		TradesIngested: prometheus.NewCounter(prometheus.CounterOpts{
			Name: "marketflow_trades_ingested_total",
			Help: "Trades accepted for settlement.",
		}),
		Instructions: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "marketflow_instructions_total",
			Help: "Settlement instructions by terminal status.",
		}, []string{"status"}),
		Settled: prometheus.NewCounter(prometheus.CounterOpts{
			Name: "marketflow_settled_total",
			Help: "Instructions that settled.",
		}),
		Failed: prometheus.NewCounter(prometheus.CounterOpts{
			Name: "marketflow_failed_total",
			Help: "Instructions that failed to settle.",
		}),
		GraphQLRequests: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "marketflow_graphql_requests_total",
			Help: "GraphQL operations, labelled by operation and result.",
		}, []string{"operation", "result"}),
		BatchLatency: prometheus.NewHistogram(prometheus.HistogramOpts{
			Name:    "marketflow_settlement_batch_seconds",
			Help:    "RunSettlement batch latency in seconds.",
			Buckets: prometheus.DefBuckets,
		}),
	}
	reg.MustRegister(m.TradesIngested, m.Instructions, m.Settled, m.Failed, m.GraphQLRequests, m.BatchLatency)
	return m
}
