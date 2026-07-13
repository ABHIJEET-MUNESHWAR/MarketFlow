// Package app is the MarketFlow application core: it ingests trades, nets them
// into settlement obligations, and settles a date's batch in parallel behind a
// bounded worker pool, guarding the settlement rail with retry + circuit breaker
// + timeout.
package app

import (
	"context"
	"log/slog"
	"time"

	"github.com/ABHIJEET-MUNESHWAR/marketflow/internal/domain"
	"github.com/ABHIJEET-MUNESHWAR/marketflow/internal/observability"
	"github.com/ABHIJEET-MUNESHWAR/marketflow/internal/pipeline"
	"github.com/ABHIJEET-MUNESHWAR/marketflow/internal/ports"
	"github.com/ABHIJEET-MUNESHWAR/marketflow/internal/resilience"
)

// Config tunes the service's batch and resilience behaviour.
type Config struct {
	RailTimeout       time.Duration
	RetryAttempts     int
	RetryBase         time.Duration
	RetryMax          time.Duration
	SettlementWorkers int
	BreakerFailures   int
	BreakerCooldown   time.Duration
	RateLimitRPS      float64
	RateLimitBurst    int
}

// Deps are the injected ports the service depends on.
type Deps struct {
	Trades       ports.TradeRepository
	Instructions ports.InstructionRepository
	Publisher    ports.EventPublisher
	Rail         ports.SettlementRail
	Predictor    ports.BreakPredictor
	Clock        ports.Clock
	IDs          ports.IDGenerator
	Logger       *slog.Logger
	Metrics      *observability.Metrics
}

// Service is the application service.
type Service struct {
	deps    Deps
	cfg     Config
	breaker *resilience.CircuitBreaker
	retry   *resilience.RetryPolicy
	limiter *resilience.RateLimiter
}

// NewService wires the service and its resilience primitives.
func NewService(d Deps, cfg Config) *Service {
	breaker := resilience.NewCircuitBreaker(resilience.BreakerConfig{
		FailureThreshold: cfg.BreakerFailures,
		Cooldown:         cfg.BreakerCooldown,
		Now:              d.Clock.Now,
	})
	retry := resilience.NewRetryPolicy(cfg.RetryAttempts, cfg.RetryBase, cfg.RetryMax)
	limiter := resilience.NewRateLimiter(cfg.RateLimitRPS, cfg.RateLimitBurst)
	if cfg.SettlementWorkers < 1 {
		cfg.SettlementWorkers = 1
	}
	return &Service{deps: d, cfg: cfg, breaker: breaker, retry: retry, limiter: limiter}
}

// IngestTrade validates and stores a trade for settlement.
func (s *Service) IngestTrade(ctx context.Context, cmd IngestTradeCommand) (IngestTradeResult, error) {
	if !s.limiter.Allow() {
		return IngestTradeResult{}, resilience.ErrRateLimited
	}
	if cmd.IdempotencyKey != "" {
		if existing, ok := s.deps.Trades.FindByIdempotencyKey(ctx, cmd.IdempotencyKey); ok {
			return IngestTradeResult{TradeID: existing, Idempotent: true}, nil
		}
	}
	symbol, err := domain.ParseSymbol(cmd.Symbol)
	if err != nil {
		return IngestTradeResult{}, err
	}
	side, err := domain.ParseSide(cmd.Side)
	if err != nil {
		return IngestTradeResult{}, err
	}
	qty, err := domain.ParseQuantity(cmd.Quantity)
	if err != nil {
		return IngestTradeResult{}, err
	}
	price, err := domain.ParseMoney(cmd.Price)
	if err != nil {
		return IngestTradeResult{}, err
	}
	t, err := domain.NewTrade(s.deps.IDs.NewID(), cmd.Account, symbol, side, qty, price, cmd.SettlementDate, s.deps.Clock.Now())
	if err != nil {
		return IngestTradeResult{}, err
	}
	if err := s.deps.Trades.Save(ctx, t, cmd.IdempotencyKey); err != nil {
		return IngestTradeResult{}, err
	}
	s.deps.Metrics.TradesIngested.Inc()
	s.deps.Publisher.Publish(ctx, domain.TradeIngested{})
	return IngestTradeResult{TradeID: t.ID()}, nil
}

// RunSettlement nets a date's trades into obligations, creates settlement
// instructions, and submits the batch in parallel through the settlement rail.
func (s *Service) RunSettlement(ctx context.Context, cmd RunSettlementCommand) (SettlementBatchResult, error) {
	start := s.deps.Clock.Now()
	defer func() {
		s.deps.Metrics.BatchLatency.Observe(s.deps.Clock.Now().Sub(start).Seconds())
	}()

	trades, err := s.deps.Trades.BySettlementDate(ctx, cmd.SettlementDate)
	if err != nil {
		return SettlementBatchResult{}, err
	}
	obligations := domain.NetTrades(trades)

	instructions := make([]*domain.SettlementInstruction, 0, len(obligations))
	for _, ob := range obligations {
		if ob.IsFlat() {
			continue
		}
		instr := domain.NewInstruction(s.deps.IDs.NewID(), ob, s.deps.Clock.Now())
		if err := s.deps.Instructions.Save(ctx, instr); err != nil {
			return SettlementBatchResult{}, err
		}
		s.deps.Publisher.Publish(ctx, instr.PullEvents()...)
		instructions = append(instructions, instr)
	}

	// Submit the whole batch in parallel with bounded concurrency.
	results := pipeline.ParallelMap(ctx, instructions, s.cfg.SettlementWorkers,
		func(c context.Context, instr *domain.SettlementInstruction) (*domain.SettlementInstruction, error) {
			return s.settleOne(c, instr)
		})

	batch := SettlementBatchResult{
		SettlementDate: cmd.SettlementDate,
		Obligations:    len(obligations),
		Instructions:   len(instructions),
	}
	for _, r := range results {
		if r.Err != nil || r.Value == nil {
			batch.Failed++
			continue
		}
		instr := r.Value
		batch.Results = append(batch.Results, InstructionResult{
			InstructionID: instr.ID(),
			Account:       instr.Obligation().Account,
			Symbol:        instr.Obligation().Symbol,
			Status:        string(instr.Status()),
			FailureReason: instr.FailureReason(),
			Attempts:      instr.Attempts(),
		})
		if instr.Status() == domain.InstrSettled {
			batch.Settled++
		} else {
			batch.Failed++
		}
	}
	return batch, nil
}

// settleOne drives a single instruction through the rail with resilience.
func (s *Service) settleOne(ctx context.Context, instr *domain.SettlementInstruction) (*domain.SettlementInstruction, error) {
	expected := instr.Version()
	if err := instr.Submit(s.deps.Clock.Now()); err != nil {
		return instr, err
	}
	_, railErr := resilience.Execute(ctx, s.breaker, func(bctx context.Context) (struct{}, error) {
		return resilience.Retry(bctx, s.retry, func(rctx context.Context) (struct{}, error) {
			return resilience.WithTimeout(rctx, s.cfg.RailTimeout, func(tctx context.Context) (struct{}, error) {
				return struct{}{}, s.deps.Rail.Submit(tctx, instr)
			})
		})
	})
	now := s.deps.Clock.Now()
	if railErr != nil {
		_ = instr.Fail(railErr.Error(), now)
		s.deps.Metrics.Failed.Inc()
		s.deps.Metrics.Instructions.WithLabelValues("FAILED").Inc()
	} else {
		_ = instr.Settle(now)
		s.deps.Metrics.Settled.Inc()
		s.deps.Metrics.Instructions.WithLabelValues("SETTLED").Inc()
	}
	if err := s.deps.Instructions.Update(ctx, instr, expected); err != nil {
		return instr, err
	}
	s.deps.Publisher.Publish(ctx, instr.PullEvents()...)
	return instr, nil
}

// Obligations returns the netting preview for a settlement date (query side).
func (s *Service) Obligations(ctx context.Context, date string) ([]ObligationView, error) {
	trades, err := s.deps.Trades.BySettlementDate(ctx, date)
	if err != nil {
		return nil, err
	}
	obligations := domain.NetTrades(trades)
	views := make([]ObligationView, 0, len(obligations))
	for _, ob := range obligations {
		views = append(views, obligationView(ob))
	}
	return views, nil
}

// GetInstruction returns a single instruction view by id.
func (s *Service) GetInstruction(ctx context.Context, id string) (InstructionView, error) {
	instr, err := s.deps.Instructions.Get(ctx, id)
	if err != nil {
		return InstructionView{}, err
	}
	return instructionView(instr), nil
}

// ListInstructions returns recent instruction views, newest first.
func (s *Service) ListInstructions(ctx context.Context, limit int) ([]InstructionView, error) {
	instrs, err := s.deps.Instructions.List(ctx, limit)
	if err != nil {
		return nil, err
	}
	views := make([]InstructionView, len(instrs))
	for i, instr := range instrs {
		views[i] = instructionView(instr)
	}
	return views, nil
}

// PredictBreaks runs the advisory break predictor over recent unsettled
// instructions.
func (s *Service) PredictBreaks(ctx context.Context, limit int) ([]BreakView, error) {
	instrs, err := s.deps.Instructions.List(ctx, limit)
	if err != nil {
		return nil, err
	}
	views := make([]BreakView, 0, len(instrs))
	for _, instr := range instrs {
		if instr.Status() == domain.InstrSettled {
			continue
		}
		p, err := s.deps.Predictor.Predict(ctx, instr)
		if err != nil {
			continue
		}
		views = append(views, BreakView{InstructionID: p.InstructionID, Probability: p.Probability, Reason: p.Reason})
	}
	return views, nil
}

// Stats returns the settlement summary read model.
func (s *Service) Stats(ctx context.Context) (ports.SettlementStats, error) {
	instrs, err := s.deps.Instructions.List(ctx, 0)
	if err != nil {
		return ports.SettlementStats{}, err
	}
	stats := ports.SettlementStats{Trades: s.deps.Trades.Count(ctx), Instructions: len(instrs)}
	for _, instr := range instrs {
		switch instr.Status() {
		case domain.InstrPending:
			stats.Pending++
		case domain.InstrSubmitted:
			stats.Submitted++
		case domain.InstrSettled:
			stats.Settled++
		case domain.InstrFailed:
			stats.Failed++
		}
	}
	return stats, nil
}

// BreakerState exposes the rail circuit-breaker state for health checks.
func (s *Service) BreakerState() string { return s.breaker.State().String() }
