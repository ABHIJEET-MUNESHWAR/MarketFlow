package graphqlapi

import (
	"context"
	"testing"
	"time"

	"github.com/graphql-go/graphql"
	"github.com/prometheus/client_golang/prometheus"

	"github.com/ABHIJEET-MUNESHWAR/marketflow/internal/adapters/ai"
	"github.com/ABHIJEET-MUNESHWAR/marketflow/internal/adapters/memory"
	"github.com/ABHIJEET-MUNESHWAR/marketflow/internal/adapters/system"
	"github.com/ABHIJEET-MUNESHWAR/marketflow/internal/app"
	"github.com/ABHIJEET-MUNESHWAR/marketflow/internal/observability"
)

func newTestSchema(t *testing.T) graphql.Schema {
	t.Helper()
	reg := prometheus.NewRegistry()
	metrics := observability.NewMetrics(reg)
	svc := app.NewService(app.Deps{
		Trades:       memory.NewTradeRepository(),
		Instructions: memory.NewInstructionRepository(),
		Publisher:    memory.NewEventBus(),
		Rail:         memory.NewSimulatedRail(),
		Predictor:    ai.NewHeuristicPredictor(),
		Clock:        system.Clock{},
		IDs:          system.IDGenerator{},
		Logger:       observability.NewLogger("error"),
		Metrics:      metrics,
	}, app.Config{
		RailTimeout: time.Second, RetryAttempts: 2, RetryBase: time.Millisecond, RetryMax: 5 * time.Millisecond,
		SettlementWorkers: 4, BreakerFailures: 100, BreakerCooldown: time.Second, RateLimitRPS: 100000, RateLimitBurst: 100000,
	})
	schema, err := NewSchema(svc, metrics)
	if err != nil {
		t.Fatalf("NewSchema: %v", err)
	}
	return schema
}

func exec(t *testing.T, schema graphql.Schema, q string) *graphql.Result {
	t.Helper()
	res := graphql.Do(graphql.Params{Schema: schema, RequestString: q, Context: context.Background()})
	if len(res.Errors) > 0 {
		t.Fatalf("graphql errors: %v", res.Errors)
	}
	return res
}

func TestGraphQLIngestNetSettle(t *testing.T) {
	schema := newTestSchema(t)

	exec(t, schema, `mutation { ingestTrade(account:"A", symbol:"AAPL", side:"BUY", quantity:"10", price:"100.00", settlementDate:"2026-07-20") { tradeId } }`)
	exec(t, schema, `mutation { ingestTrade(account:"A", symbol:"AAPL", side:"SELL", quantity:"4", price:"110.00", settlementDate:"2026-07-20") { tradeId } }`)

	res := exec(t, schema, `query { obligations(settlementDate:"2026-07-20") { account symbol netQty netCash } }`)
	obs := res.Data.(map[string]interface{})["obligations"].([]interface{})
	if len(obs) != 1 {
		t.Fatalf("obligations = %v", obs)
	}
	o := obs[0].(map[string]interface{})
	if o["netQty"] != "6.000" || o["netCash"] != "-560.0000" {
		t.Fatalf("obligation = %v", o)
	}

	res = exec(t, schema, `mutation { runSettlement(settlementDate:"2026-07-20") { obligations instructions settled failed } }`)
	batch := res.Data.(map[string]interface{})["runSettlement"].(map[string]interface{})
	if batch["instructions"] != 1 || batch["settled"] != 1 {
		t.Fatalf("batch = %v", batch)
	}

	res = exec(t, schema, `query { stats { trades settled failed } }`)
	stats := res.Data.(map[string]interface{})["stats"].(map[string]interface{})
	if stats["trades"] != 2 || stats["settled"] != 1 {
		t.Fatalf("stats = %v", stats)
	}
}

func TestGraphQLHealth(t *testing.T) {
	schema := newTestSchema(t)
	res := exec(t, schema, `query { health { status breaker } }`)
	h := res.Data.(map[string]interface{})["health"].(map[string]interface{})
	if h["status"] != "ok" {
		t.Fatalf("health = %v", h)
	}
}
