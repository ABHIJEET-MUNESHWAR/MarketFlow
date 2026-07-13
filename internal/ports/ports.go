// Package ports declares the hexagonal interfaces the MarketFlow core depends on.
package ports

import (
	"context"
	"errors"
	"time"

	"github.com/ABHIJEET-MUNESHWAR/marketflow/internal/domain"
)

// Repository / concurrency errors surfaced by adapters.
var (
	ErrNotFound        = errors.New("ports: not found")
	ErrVersionConflict = errors.New("ports: optimistic concurrency conflict")
	ErrDuplicate       = errors.New("ports: duplicate id")
)

// Clock abstracts wall-clock time for deterministic tests.
type Clock interface {
	Now() time.Time
}

// IDGenerator issues unique identifiers.
type IDGenerator interface {
	NewID() string
}

// TradeRepository persists trades partitioned by settlement date.
type TradeRepository interface {
	Save(ctx context.Context, t *domain.Trade, idempotencyKey string) error
	FindByIdempotencyKey(ctx context.Context, key string) (string, bool)
	BySettlementDate(ctx context.Context, date string) ([]*domain.Trade, error)
	Count(ctx context.Context) int
}

// InstructionRepository persists settlement instructions with optimistic
// concurrency.
type InstructionRepository interface {
	Save(ctx context.Context, i *domain.SettlementInstruction) error
	Update(ctx context.Context, i *domain.SettlementInstruction, expectedVersion int) error
	Get(ctx context.Context, id string) (*domain.SettlementInstruction, error)
	List(ctx context.Context, limit int) ([]*domain.SettlementInstruction, error)
}

// EventPublisher publishes domain events (CQRS write→read).
type EventPublisher interface {
	Publish(ctx context.Context, events ...domain.Event)
}

// SettlementRail submits an instruction to an external settlement venue. It
// returns an error if the venue rejects or fails the settlement.
type SettlementRail interface {
	Submit(ctx context.Context, i *domain.SettlementInstruction) error
}

// BreakPrediction is the advisory output of the AI settlement-break predictor.
type BreakPrediction struct {
	InstructionID string
	Probability   float64 // 0..1 likelihood of a settlement break
	Reason        string
}

// BreakPredictor estimates the likelihood that an instruction will fail to
// settle. It is strictly advisory and never gates settlement.
type BreakPredictor interface {
	Predict(ctx context.Context, i *domain.SettlementInstruction) (BreakPrediction, error)
}

// SettlementStats is the read-model summary served by the stats query.
type SettlementStats struct {
	Trades       int
	Instructions int
	Pending      int
	Submitted    int
	Settled      int
	Failed       int
}
