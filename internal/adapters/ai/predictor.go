// Package ai provides the settlement-break predictor. A deterministic heuristic
// estimates break risk from the obligation size and prior attempts; an optional
// LLM can refine the rationale but never changes the numeric floor and degrades
// safely to the heuristic. Predictions are advisory and never gate settlement.
package ai

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/ABHIJEET-MUNESHWAR/marketflow/internal/domain"
	"github.com/ABHIJEET-MUNESHWAR/marketflow/internal/ports"
)

// HeuristicPredictor scores break risk deterministically.
type HeuristicPredictor struct {
	// LargeCashUSDCents is the notional above which risk is elevated.
	LargeCashUSDCents int64
}

// NewHeuristicPredictor builds a heuristic predictor with a default threshold.
func NewHeuristicPredictor() *HeuristicPredictor {
	return &HeuristicPredictor{LargeCashUSDCents: 1_000_000 * 10000} // $1,000,000
}

// score returns a deterministic 0..1 break probability and a reason.
func (h *HeuristicPredictor) score(i *domain.SettlementInstruction) (float64, string) {
	ob := i.Obligation()
	if ob.IsFlat() {
		return 0, "flat obligation nets to zero"
	}
	reasons := make([]string, 0, 3)
	risk := 0.05 // base

	cash := int64(ob.NetCash)
	if cash < 0 {
		cash = -cash
	}
	if h.LargeCashUSDCents > 0 && cash >= h.LargeCashUSDCents {
		risk += 0.4
		reasons = append(reasons, "large net cash leg")
	}
	if attempts := i.Attempts(); attempts > 0 {
		risk += 0.2 * float64(attempts)
		reasons = append(reasons, "prior failed attempts")
	}
	if i.Status() == domain.InstrFailed {
		risk += 0.2
		reasons = append(reasons, "currently failed")
	}
	if risk > 1 {
		risk = 1
	}
	if len(reasons) == 0 {
		reasons = append(reasons, "nominal risk")
	}
	return risk, strings.Join(reasons, "; ")
}

// Predict implements ports.BreakPredictor.
func (h *HeuristicPredictor) Predict(_ context.Context, i *domain.SettlementInstruction) (ports.BreakPrediction, error) {
	p, reason := h.score(i)
	return ports.BreakPrediction{InstructionID: i.ID(), Probability: p, Reason: reason}, nil
}

// ChatCompleter is the minimal LLM seam, trivial to fake in tests.
type ChatCompleter interface {
	Complete(ctx context.Context, prompt string) (string, error)
}

// LLMPredictor refines the heuristic score with an agentic model, taking the
// MAX of the two probabilities (the model may raise risk but never lower the
// heuristic floor) and falling back to the heuristic on any error.
type LLMPredictor struct {
	base  *HeuristicPredictor
	model ChatCompleter
}

// NewLLMPredictor wraps a heuristic predictor with an LLM completer.
func NewLLMPredictor(base *HeuristicPredictor, model ChatCompleter) *LLMPredictor {
	return &LLMPredictor{base: base, model: model}
}

// Predict implements ports.BreakPredictor with a heuristic floor.
func (l *LLMPredictor) Predict(ctx context.Context, i *domain.SettlementInstruction) (ports.BreakPrediction, error) {
	base, _ := l.base.Predict(ctx, i)
	if l.model == nil {
		return base, nil
	}
	ob := i.Obligation()
	prompt := fmt.Sprintf(
		"Reply with ONLY a settlement-break probability 0.0-1.0 for: account=%s symbol=%s netQty=%s netCash=%s attempts=%d.",
		ob.Account, ob.Symbol, ob.NetQty, ob.NetCash, i.Attempts())
	out, err := l.model.Complete(ctx, prompt)
	if err != nil {
		return base, nil
	}
	p, err := strconv.ParseFloat(strings.TrimSpace(out), 64)
	if err != nil || p < 0 || p > 1 || p <= base.Probability {
		return base, nil
	}
	return ports.BreakPrediction{InstructionID: i.ID(), Probability: p, Reason: "model-elevated: " + base.Reason}, nil
}

var (
	_ ports.BreakPredictor = (*HeuristicPredictor)(nil)
	_ ports.BreakPredictor = (*LLMPredictor)(nil)
)
