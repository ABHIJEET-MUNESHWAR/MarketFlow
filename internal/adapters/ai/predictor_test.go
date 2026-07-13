package ai

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/ABHIJEET-MUNESHWAR/marketflow/internal/domain"
)

func mkInstr(t *testing.T, netCash string) *domain.SettlementInstruction {
	t.Helper()
	q, _ := domain.ParseQuantity("6")
	c, _ := domain.ParseMoney(netCash)
	ob := domain.SettlementObligation{SettlementDate: "2026-07-20", Account: "A", Symbol: "AAPL", NetQty: q, NetCash: c}
	return domain.NewInstruction("stl-1", ob, time.Now())
}

type fake struct {
	out string
	err error
}

func (f fake) Complete(_ context.Context, _ string) (string, error) { return f.out, f.err }

func TestHeuristicFlatIsZeroRisk(t *testing.T) {
	q, _ := domain.ParseQuantity("0")
	c, _ := domain.ParseMoney("0")
	ob := domain.SettlementObligation{SettlementDate: "2026-07-20", Account: "A", Symbol: "AAPL", NetQty: q, NetCash: c}
	i := domain.NewInstruction("stl", ob, time.Now())
	p, _ := NewHeuristicPredictor().Predict(context.Background(), i)
	if p.Probability != 0 {
		t.Fatalf("flat obligation risk = %v", p.Probability)
	}
}

func TestHeuristicLargeCashElevatesRisk(t *testing.T) {
	small, _ := NewHeuristicPredictor().Predict(context.Background(), mkInstr(t, "-100.00"))
	big, _ := NewHeuristicPredictor().Predict(context.Background(), mkInstr(t, "-2000000.00"))
	if big.Probability <= small.Probability {
		t.Fatalf("large cash should raise risk: small=%v big=%v", small.Probability, big.Probability)
	}
}

func TestLLMRaisesButNeverLowers(t *testing.T) {
	h := NewHeuristicPredictor()
	i := mkInstr(t, "-100.00")
	base, _ := h.Predict(context.Background(), i)

	up, _ := NewLLMPredictor(h, fake{out: "0.9"}).Predict(context.Background(), i)
	if up.Probability != 0.9 {
		t.Fatalf("model should raise risk to 0.9, got %v", up.Probability)
	}
	down, _ := NewLLMPredictor(h, fake{out: "0.0"}).Predict(context.Background(), i)
	if down.Probability != base.Probability {
		t.Fatalf("model must not lower below the heuristic floor %v, got %v", base.Probability, down.Probability)
	}
}

func TestLLMFailsSafeToHeuristic(t *testing.T) {
	h := NewHeuristicPredictor()
	i := mkInstr(t, "-100.00")
	base, _ := h.Predict(context.Background(), i)
	p, _ := NewLLMPredictor(h, fake{err: errors.New("timeout")}).Predict(context.Background(), i)
	if p.Probability != base.Probability {
		t.Fatalf("expected heuristic fallback %v, got %v", base.Probability, p.Probability)
	}
}
