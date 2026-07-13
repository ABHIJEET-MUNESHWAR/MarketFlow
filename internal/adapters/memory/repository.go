// Package memory provides in-memory adapter implementations of the ports.
package memory

import (
	"context"
	"sort"
	"sync"

	"github.com/ABHIJEET-MUNESHWAR/marketflow/internal/domain"
	"github.com/ABHIJEET-MUNESHWAR/marketflow/internal/ports"
)

// TradeRepository stores trades partitioned by settlement date, so a settlement
// batch for a date reads only that date's partition.
type TradeRepository struct {
	mu     sync.RWMutex
	byDate map[string]map[string]domain.TradeSnapshot
	idem   map[string]string
}

// NewTradeRepository builds an empty date-partitioned trade repository.
func NewTradeRepository() *TradeRepository {
	return &TradeRepository{
		byDate: make(map[string]map[string]domain.TradeSnapshot),
		idem:   make(map[string]string),
	}
}

// Save stores a trade in its settlement-date partition.
func (r *TradeRepository) Save(_ context.Context, t *domain.Trade, idempotencyKey string) error {
	snap := t.Snapshot()
	r.mu.Lock()
	defer r.mu.Unlock()
	part := r.byDate[snap.SettlementDate]
	if part == nil {
		part = make(map[string]domain.TradeSnapshot)
		r.byDate[snap.SettlementDate] = part
	}
	if _, exists := part[snap.ID]; exists {
		return ports.ErrDuplicate
	}
	part[snap.ID] = snap
	if idempotencyKey != "" {
		r.idem[idempotencyKey] = snap.ID
	}
	return nil
}

// FindByIdempotencyKey returns a previously stored trade id for key.
func (r *TradeRepository) FindByIdempotencyKey(_ context.Context, key string) (string, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	id, ok := r.idem[key]
	return id, ok
}

// BySettlementDate returns all trades settling on date, ordered by id.
func (r *TradeRepository) BySettlementDate(_ context.Context, date string) ([]*domain.Trade, error) {
	r.mu.RLock()
	part := r.byDate[date]
	snaps := make([]domain.TradeSnapshot, 0, len(part))
	for _, s := range part {
		snaps = append(snaps, s)
	}
	r.mu.RUnlock()
	sort.Slice(snaps, func(i, j int) bool { return snaps[i].ID < snaps[j].ID })
	out := make([]*domain.Trade, len(snaps))
	for i, s := range snaps {
		out[i] = domain.RehydrateTrade(s)
	}
	return out, nil
}

// Count returns the total number of stored trades.
func (r *TradeRepository) Count(_ context.Context) int {
	r.mu.RLock()
	defer r.mu.RUnlock()
	n := 0
	for _, part := range r.byDate {
		n += len(part)
	}
	return n
}

// InstructionRepository stores settlement instructions with optimistic
// concurrency control.
type InstructionRepository struct {
	mu     sync.RWMutex
	instrs map[string]domain.InstructionSnapshot
}

// NewInstructionRepository builds an empty instruction repository.
func NewInstructionRepository() *InstructionRepository {
	return &InstructionRepository{instrs: make(map[string]domain.InstructionSnapshot)}
}

// Save stores a new instruction.
func (r *InstructionRepository) Save(_ context.Context, i *domain.SettlementInstruction) error {
	snap := i.Snapshot()
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, exists := r.instrs[snap.ID]; exists {
		return ports.ErrDuplicate
	}
	r.instrs[snap.ID] = snap
	return nil
}

// Update stores a mutated instruction under optimistic concurrency control.
func (r *InstructionRepository) Update(_ context.Context, i *domain.SettlementInstruction, expectedVersion int) error {
	snap := i.Snapshot()
	r.mu.Lock()
	defer r.mu.Unlock()
	cur, ok := r.instrs[snap.ID]
	if !ok {
		return ports.ErrNotFound
	}
	if cur.Version != expectedVersion {
		return ports.ErrVersionConflict
	}
	r.instrs[snap.ID] = snap
	return nil
}

// Get returns a rehydrated copy of the instruction.
func (r *InstructionRepository) Get(_ context.Context, id string) (*domain.SettlementInstruction, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	snap, ok := r.instrs[id]
	if !ok {
		return nil, ports.ErrNotFound
	}
	return domain.RehydrateInstruction(snap), nil
}

// List returns up to limit instructions, newest first by creation time.
func (r *InstructionRepository) List(_ context.Context, limit int) ([]*domain.SettlementInstruction, error) {
	r.mu.RLock()
	snaps := make([]domain.InstructionSnapshot, 0, len(r.instrs))
	for _, s := range r.instrs {
		snaps = append(snaps, s)
	}
	r.mu.RUnlock()
	sort.Slice(snaps, func(i, j int) bool { return snaps[i].CreatedAt.After(snaps[j].CreatedAt) })
	if limit > 0 && len(snaps) > limit {
		snaps = snaps[:limit]
	}
	out := make([]*domain.SettlementInstruction, len(snaps))
	for i, s := range snaps {
		out[i] = domain.RehydrateInstruction(s)
	}
	return out, nil
}

var (
	_ ports.TradeRepository       = (*TradeRepository)(nil)
	_ ports.InstructionRepository = (*InstructionRepository)(nil)
)
