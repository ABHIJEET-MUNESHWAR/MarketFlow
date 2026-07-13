package domain

import (
	"errors"
	"testing"
	"time"
)

func mkInstruction(t *testing.T) *SettlementInstruction {
	t.Helper()
	q, _ := ParseQuantity("6")
	c, _ := ParseMoney("-560.00")
	ob := SettlementObligation{SettlementDate: "2026-07-20", Account: "A", Symbol: "AAPL", NetQty: q, NetCash: c}
	return NewInstruction("stl-1", ob, time.Now())
}

func TestInstructionLifecycleSettle(t *testing.T) {
	i := mkInstruction(t)
	if i.Status() != InstrPending {
		t.Fatalf("status=%s", i.Status())
	}
	if err := i.Submit(time.Now()); err != nil {
		t.Fatal(err)
	}
	if i.Status() != InstrSubmitted || i.Attempts() != 1 {
		t.Fatalf("after submit: %s attempts=%d", i.Status(), i.Attempts())
	}
	if err := i.Settle(time.Now()); err != nil {
		t.Fatal(err)
	}
	if i.Status() != InstrSettled || !i.Status().IsTerminal() {
		t.Fatalf("after settle: %s", i.Status())
	}
}

func TestInstructionFailThenRetry(t *testing.T) {
	i := mkInstruction(t)
	_ = i.Submit(time.Now())
	if err := i.Fail("rail down", time.Now()); err != nil {
		t.Fatal(err)
	}
	if i.Status() != InstrFailed || i.FailureReason() != "rail down" {
		t.Fatalf("after fail: %s reason=%s", i.Status(), i.FailureReason())
	}
	// FAILED may be re-submitted (retry).
	if err := i.Submit(time.Now()); err != nil {
		t.Fatal(err)
	}
	if i.Status() != InstrSubmitted || i.Attempts() != 2 {
		t.Fatalf("after retry: %s attempts=%d", i.Status(), i.Attempts())
	}
}

func TestInstructionIllegalTransitions(t *testing.T) {
	i := mkInstruction(t)
	// cannot settle a PENDING instruction (must submit first)
	if err := i.Settle(time.Now()); !errors.Is(err, ErrInvalidTransition) {
		t.Fatalf("want ErrInvalidTransition, got %v", err)
	}
	_ = i.Submit(time.Now())
	_ = i.Settle(time.Now())
	// cannot submit a settled instruction
	if err := i.Submit(time.Now()); !errors.Is(err, ErrInvalidTransition) {
		t.Fatalf("want ErrInvalidTransition on settled, got %v", err)
	}
}

func TestInstructionSnapshotRehydrate(t *testing.T) {
	i := mkInstruction(t)
	_ = i.Submit(time.Now())
	clone := RehydrateInstruction(i.Snapshot())
	if clone.Status() != i.Status() || clone.Version() != i.Version() || clone.Attempts() != i.Attempts() {
		t.Fatal("snapshot/rehydrate mismatch")
	}
}

func TestInstructionEvents(t *testing.T) {
	i := mkInstruction(t)
	created := i.PullEvents()
	if len(created) != 1 {
		t.Fatalf("want 1 InstructionCreated, got %d", len(created))
	}
	if _, ok := created[0].(InstructionCreated); !ok {
		t.Fatalf("first event = %T", created[0])
	}
}
