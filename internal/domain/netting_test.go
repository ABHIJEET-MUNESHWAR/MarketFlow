package domain

import (
	"testing"
	"time"
)

func trade(t *testing.T, id, account string, side Side, qty, price, symbol, date string) *Trade {
	t.Helper()
	q, _ := ParseQuantity(qty)
	p, _ := ParseMoney(price)
	sym, _ := ParseSymbol(symbol)
	tr, err := NewTrade(id, account, sym, side, q, p, date, time.Now())
	if err != nil {
		t.Fatalf("NewTrade: %v", err)
	}
	return tr
}

func findObligation(obs []SettlementObligation, account, symbol string) (SettlementObligation, bool) {
	for _, o := range obs {
		if o.Account == account && o.Symbol == symbol {
			return o, true
		}
	}
	return SettlementObligation{}, false
}

func TestNetTradesMultilateral(t *testing.T) {
	// Account A: buy 10 @ 100 and sell 4 @ 110 of AAPL settling the same day.
	trades := []*Trade{
		trade(t, "t1", "A", SideBuy, "10", "100.00", "AAPL", "2026-07-20"),
		trade(t, "t2", "A", SideSell, "4", "110.00", "AAPL", "2026-07-20"),
	}
	obs := NetTrades(trades)
	o, ok := findObligation(obs, "A", "AAPL")
	if !ok {
		t.Fatal("missing A/AAPL obligation")
	}
	if o.NetQty.String() != "6.000" {
		t.Fatalf("net qty = %s want 6.000", o.NetQty.String())
	}
	// -1000 (buy) + 440 (sell) = -560
	if o.NetCash.String() != "-560.0000" {
		t.Fatalf("net cash = %s want -560.0000", o.NetCash.String())
	}
}

func TestNetTradesFlatNetsToZero(t *testing.T) {
	trades := []*Trade{
		trade(t, "t1", "A", SideBuy, "5", "100.00", "AAPL", "2026-07-20"),
		trade(t, "t2", "A", SideSell, "5", "100.00", "AAPL", "2026-07-20"),
	}
	obs := NetTrades(trades)
	o, _ := findObligation(obs, "A", "AAPL")
	if !o.IsFlat() {
		t.Fatalf("expected flat obligation, got qty=%s cash=%s", o.NetQty, o.NetCash)
	}
}

func TestNetTradesGroupsAndSorts(t *testing.T) {
	trades := []*Trade{
		trade(t, "t1", "B", SideBuy, "1", "10.00", "MSFT", "2026-07-20"),
		trade(t, "t2", "A", SideBuy, "1", "10.00", "AAPL", "2026-07-20"),
		trade(t, "t3", "A", SideBuy, "1", "10.00", "AAPL", "2026-07-21"),
	}
	obs := NetTrades(trades)
	if len(obs) != 3 {
		t.Fatalf("want 3 obligations, got %d", len(obs))
	}
	// deterministic sort by key (date|account|symbol)
	for i := 1; i < len(obs); i++ {
		if obs[i-1].Key() > obs[i].Key() {
			t.Fatalf("obligations not sorted: %s > %s", obs[i-1].Key(), obs[i].Key())
		}
	}
}
