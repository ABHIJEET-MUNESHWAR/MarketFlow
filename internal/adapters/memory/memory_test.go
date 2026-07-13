package memory

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/ABHIJEET-MUNESHWAR/marketflow/internal/domain"
	"github.com/ABHIJEET-MUNESHWAR/marketflow/internal/ports"
)

func mkTrade(t *testing.T, id, account string, side domain.Side, qty, price, date string) *domain.Trade {
	t.Helper()
	q, _ := domain.ParseQuantity(qty)
	p, _ := domain.ParseMoney(price)
	sym, _ := domain.ParseSymbol("AAPL")
	tr, err := domain.NewTrade(id, account, sym, side, q, p, date, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	return tr
}

func mkInstr(t *testing.T, id string) *domain.SettlementInstruction {
	t.Helper()
	q, _ := domain.ParseQuantity("6")
	c, _ := domain.ParseMoney("-560.00")
	ob := domain.SettlementObligation{SettlementDate: "2026-07-20", Account: "A", Symbol: "AAPL", NetQty: q, NetCash: c}
	return domain.NewInstruction(id, ob, time.Now())
}

func TestTradeRepoPartitionByDate(t *testing.T) {
	r := NewTradeRepository()
	_ = r.Save(context.Background(), mkTrade(t, "t1", "A", domain.SideBuy, "1", "100.00", "2026-07-20"), "")
	_ = r.Save(context.Background(), mkTrade(t, "t2", "A", domain.SideBuy, "1", "100.00", "2026-07-21"), "")
	d20, _ := r.BySettlementDate(context.Background(), "2026-07-20")
	if len(d20) != 1 || d20[0].ID() != "t1" {
		t.Fatalf("date partition = %v", d20)
	}
	if r.Count(context.Background()) != 2 {
		t.Fatalf("count = %d", r.Count(context.Background()))
	}
}

func TestTradeRepoDuplicateAndIdempotency(t *testing.T) {
	r := NewTradeRepository()
	_ = r.Save(context.Background(), mkTrade(t, "t1", "A", domain.SideBuy, "1", "100.00", "2026-07-20"), "idem-1")
	if err := r.Save(context.Background(), mkTrade(t, "t1", "A", domain.SideBuy, "1", "100.00", "2026-07-20"), ""); !errors.Is(err, ports.ErrDuplicate) {
		t.Fatalf("want ErrDuplicate, got %v", err)
	}
	if id, ok := r.FindByIdempotencyKey(context.Background(), "idem-1"); !ok || id != "t1" {
		t.Fatalf("idem lookup: %q %v", id, ok)
	}
}

func TestInstructionRepoConcurrency(t *testing.T) {
	r := NewInstructionRepository()
	i := mkInstr(t, "stl-1")
	_ = r.Save(context.Background(), i) // v0
	_ = i.Submit(time.Now())            // v1
	if err := r.Update(context.Background(), i, 0); err != nil {
		t.Fatalf("update v0: %v", err)
	}
	got, _ := r.Get(context.Background(), "stl-1")
	if got.Status() != domain.InstrSubmitted {
		t.Fatalf("status=%s", got.Status())
	}
	stale, _ := r.Get(context.Background(), "stl-1") // v1
	_ = stale.Settle(time.Now())                     // v2
	if err := r.Update(context.Background(), stale, 0); !errors.Is(err, ports.ErrVersionConflict) {
		t.Fatalf("want ErrVersionConflict, got %v", err)
	}
	list, _ := r.List(context.Background(), 10)
	if len(list) != 1 {
		t.Fatalf("list = %d", len(list))
	}
}

func TestSimulatedRail(t *testing.T) {
	r := NewSimulatedRail()
	i := mkInstr(t, "stl-1")
	if err := r.Submit(context.Background(), i); err != nil {
		t.Fatalf("healthy submit: %v", err)
	}
	r.FailFirst(2)
	if r.Submit(context.Background(), i) == nil {
		t.Fatal("first submit should fail")
	}
	if r.Submit(context.Background(), i) == nil {
		t.Fatal("second submit should fail")
	}
	if err := r.Submit(context.Background(), i); err != nil {
		t.Fatalf("third submit should succeed: %v", err)
	}
	r.SetFailAll(true)
	if r.Submit(context.Background(), i) == nil {
		t.Fatal("failAll submit should fail")
	}
}

func TestEventBusOrderedDelivery(t *testing.T) {
	bus := NewEventBus()
	defer bus.Close()
	var mu sync.Mutex
	var got []string
	bus.SubscribeAll(func(_ context.Context, e domain.Event) {
		mu.Lock()
		got = append(got, e.EventName())
		mu.Unlock()
	})
	i := mkInstr(t, "stl-1")
	_ = i.Submit(time.Now())
	bus.Publish(context.Background(), i.PullEvents()...)
	bus.Wait()
	if len(got) != 2 || got[0] != "InstructionCreated" || got[1] != "InstructionSubmitted" {
		t.Fatalf("ordering = %v", got)
	}
}
