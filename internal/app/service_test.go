package app_test

import (
	"context"
	"strconv"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"

	"github.com/ABHIJEET-MUNESHWAR/marketflow/internal/adapters/ai"
	"github.com/ABHIJEET-MUNESHWAR/marketflow/internal/adapters/memory"
	"github.com/ABHIJEET-MUNESHWAR/marketflow/internal/adapters/system"
	"github.com/ABHIJEET-MUNESHWAR/marketflow/internal/app"
	"github.com/ABHIJEET-MUNESHWAR/marketflow/internal/observability"
)

const settleDate = "2026-07-20"

func newSvc(t *testing.T) (*app.Service, *memory.SimulatedRail) {
	t.Helper()
	reg := prometheus.NewRegistry()
	metrics := observability.NewMetrics(reg)
	rail := memory.NewSimulatedRail()
	svc := app.NewService(app.Deps{
		Trades:       memory.NewTradeRepository(),
		Instructions: memory.NewInstructionRepository(),
		Publisher:    memory.NewEventBus(),
		Rail:         rail,
		Predictor:    ai.NewHeuristicPredictor(),
		Clock:        system.Clock{},
		IDs:          system.IDGenerator{},
		Logger:       observability.NewLogger("error"),
		Metrics:      metrics,
	}, app.Config{
		RailTimeout:       time.Second,
		RetryAttempts:     3,
		RetryBase:         time.Millisecond,
		RetryMax:          5 * time.Millisecond,
		SettlementWorkers: 4,
		BreakerFailures:   100,
		BreakerCooldown:   time.Second,
		RateLimitRPS:      100000,
		RateLimitBurst:    100000,
	})
	return svc, rail
}

func ingest(t *testing.T, svc *app.Service, account, side, qty, price string) {
	t.Helper()
	_, err := svc.IngestTrade(context.Background(), app.IngestTradeCommand{
		Account: account, Symbol: "AAPL", Side: side, Quantity: qty, Price: price, SettlementDate: settleDate,
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestIngestNetAndSettle(t *testing.T) {
	svc, _ := newSvc(t)
	ingest(t, svc, "A", "BUY", "10", "100.00")
	ingest(t, svc, "A", "SELL", "4", "110.00")

	obs, _ := svc.Obligations(context.Background(), settleDate)
	if len(obs) != 1 || obs[0].NetQty != "6.000" || obs[0].NetCash != "-560.0000" {
		t.Fatalf("obligations = %+v", obs)
	}

	batch, err := svc.RunSettlement(context.Background(), app.RunSettlementCommand{SettlementDate: settleDate})
	if err != nil {
		t.Fatal(err)
	}
	if batch.Instructions != 1 || batch.Settled != 1 || batch.Failed != 0 {
		t.Fatalf("batch = %+v", batch)
	}
	stats, _ := svc.Stats(context.Background())
	if stats.Settled != 1 || stats.Trades != 2 {
		t.Fatalf("stats = %+v", stats)
	}
}

func TestSettlementRetriesTransientFailures(t *testing.T) {
	svc, rail := newSvc(t)
	rail.FailFirst(2) // 3 retry attempts -> succeeds on the third
	ingest(t, svc, "A", "BUY", "10", "100.00")
	batch, _ := svc.RunSettlement(context.Background(), app.RunSettlementCommand{SettlementDate: settleDate})
	if batch.Settled != 1 {
		t.Fatalf("retry should settle: %+v", batch)
	}
}

func TestSettlementRailDownFails(t *testing.T) {
	svc, rail := newSvc(t)
	rail.SetFailAll(true)
	ingest(t, svc, "A", "BUY", "10", "100.00")
	batch, _ := svc.RunSettlement(context.Background(), app.RunSettlementCommand{SettlementDate: settleDate})
	if batch.Failed != 1 || batch.Settled != 0 {
		t.Fatalf("batch = %+v", batch)
	}
	instrs, _ := svc.ListInstructions(context.Background(), 10)
	if len(instrs) != 1 || instrs[0].Status != "FAILED" {
		t.Fatalf("instructions = %+v", instrs)
	}
}

func TestFlatObligationsSkipped(t *testing.T) {
	svc, _ := newSvc(t)
	ingest(t, svc, "A", "BUY", "5", "100.00")
	ingest(t, svc, "A", "SELL", "5", "100.00")
	batch, _ := svc.RunSettlement(context.Background(), app.RunSettlementCommand{SettlementDate: settleDate})
	if batch.Instructions != 0 {
		t.Fatalf("flat obligation should create no instruction: %+v", batch)
	}
}

func TestParallelMultiAccountSettlement(t *testing.T) {
	svc, _ := newSvc(t)
	for i := 0; i < 10; i++ {
		ingest(t, svc, "acct-"+strconv.Itoa(i), "BUY", "10", "100.00")
	}
	batch, _ := svc.RunSettlement(context.Background(), app.RunSettlementCommand{SettlementDate: settleDate})
	if batch.Instructions != 10 || batch.Settled != 10 {
		t.Fatalf("batch = %+v", batch)
	}
}

func TestPredictBreaksAfterFailure(t *testing.T) {
	svc, rail := newSvc(t)
	rail.SetFailAll(true)
	ingest(t, svc, "A", "BUY", "10", "100.00")
	_, _ = svc.RunSettlement(context.Background(), app.RunSettlementCommand{SettlementDate: settleDate})
	breaks, _ := svc.PredictBreaks(context.Background(), 10)
	if len(breaks) == 0 || breaks[0].Probability <= 0 {
		t.Fatalf("expected a break prediction, got %+v", breaks)
	}
}

func TestIdempotentIngest(t *testing.T) {
	svc, _ := newSvc(t)
	cmd := app.IngestTradeCommand{Account: "A", Symbol: "AAPL", Side: "BUY", Quantity: "1", Price: "100.00", SettlementDate: settleDate, IdempotencyKey: "k1"}
	r1, _ := svc.IngestTrade(context.Background(), cmd)
	r2, _ := svc.IngestTrade(context.Background(), cmd)
	if !r2.Idempotent || r2.TradeID != r1.TradeID {
		t.Fatalf("idempotency failed: %+v %+v", r1, r2)
	}
}

func TestIngestValidationError(t *testing.T) {
	svc, _ := newSvc(t)
	_, err := svc.IngestTrade(context.Background(), app.IngestTradeCommand{
		Account: "A", Symbol: "AAPL", Side: "HOLD", Quantity: "1", Price: "100.00", SettlementDate: settleDate,
	})
	if err == nil {
		t.Fatal("expected side validation error")
	}
}
