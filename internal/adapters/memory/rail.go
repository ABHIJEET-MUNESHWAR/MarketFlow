package memory

import (
	"context"
	"errors"
	"sync"

	"github.com/ABHIJEET-MUNESHWAR/marketflow/internal/domain"
	"github.com/ABHIJEET-MUNESHWAR/marketflow/internal/ports"
)

// Rail errors returned by the simulated settlement venue.
var (
	errRailDown      = errors.New("rail: settlement venue unavailable")
	errRailTransient = errors.New("rail: transient settlement failure")
)

// SimulatedRail is a deterministic stand-in for an external settlement venue,
// with knobs to exercise retry / circuit-breaker behaviour.
type SimulatedRail struct {
	mu        sync.Mutex
	failAll   bool
	failFirst int
	submitted int
}

// NewSimulatedRail builds a healthy rail.
func NewSimulatedRail() *SimulatedRail { return &SimulatedRail{} }

// SetFailAll makes every Submit fail (venue outage).
func (r *SimulatedRail) SetFailAll(on bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.failAll = on
}

// FailFirst makes the next n Submit calls fail transiently (exercises retry).
func (r *SimulatedRail) FailFirst(n int) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.failFirst = n
}

// Submitted returns the number of Submit calls seen (test aid).
func (r *SimulatedRail) Submitted() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.submitted
}

// Submit settles the instruction, honouring the configured failure knobs.
func (r *SimulatedRail) Submit(ctx context.Context, _ *domain.SettlementInstruction) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.submitted++
	if r.failAll {
		return errRailDown
	}
	if r.failFirst > 0 {
		r.failFirst--
		return errRailTransient
	}
	return nil
}

var _ ports.SettlementRail = (*SimulatedRail)(nil)
