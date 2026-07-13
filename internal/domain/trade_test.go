package domain

import (
	"errors"
	"testing"
	"time"
)

func mkTrade(t *testing.T, account string, side Side, qty, price, date string) *Trade {
	t.Helper()
	q, _ := ParseQuantity(qty)
	p, _ := ParseMoney(price)
	sym, _ := ParseSymbol("AAPL")
	tr, err := NewTrade("trd-1", account, sym, side, q, p, date, time.Now())
	if err != nil {
		t.Fatalf("NewTrade: %v", err)
	}
	return tr
}

func TestNewTradeValidation(t *testing.T) {
	sym, _ := ParseSymbol("AAPL")
	q, _ := ParseQuantity("1")
	p, _ := ParseMoney("100.00")
	now := time.Now()
	if _, err := NewTrade("", "acct", sym, SideBuy, q, p, "2026-07-20", now); !errors.Is(err, ErrEmptyID) {
		t.Fatalf("want ErrEmptyID, got %v", err)
	}
	if _, err := NewTrade("id", "", sym, SideBuy, q, p, "2026-07-20", now); !errors.Is(err, ErrEmptyAccount) {
		t.Fatalf("want ErrEmptyAccount, got %v", err)
	}
	if _, err := NewTrade("id", "acct", sym, SideBuy, 0, p, "2026-07-20", now); !errors.Is(err, ErrInvalidQuantity) {
		t.Fatalf("want ErrInvalidQuantity, got %v", err)
	}
	if _, err := NewTrade("id", "acct", sym, SideBuy, q, p, "20-07-2026", now); !errors.Is(err, ErrInvalidDate) {
		t.Fatalf("want ErrInvalidDate, got %v", err)
	}
}

func TestCashLegAndSignedQty(t *testing.T) {
	buy := mkTrade(t, "acct", SideBuy, "10", "100.00", "2026-07-20")
	cash, _ := buy.CashLeg()
	if cash.String() != "-1000.0000" {
		t.Fatalf("buy cash leg = %s", cash.String())
	}
	if buy.SignedQty().String() != "10.000" {
		t.Fatalf("buy signed qty = %s", buy.SignedQty().String())
	}
	sell := mkTrade(t, "acct", SideSell, "4", "110.00", "2026-07-20")
	cash, _ = sell.CashLeg()
	if cash.String() != "440.0000" {
		t.Fatalf("sell cash leg = %s", cash.String())
	}
	if sell.SignedQty().String() != "-4.000" {
		t.Fatalf("sell signed qty = %s", sell.SignedQty().String())
	}
}

func TestTradeSnapshotRehydrate(t *testing.T) {
	tr := mkTrade(t, "acct", SideBuy, "10", "100.00", "2026-07-20")
	clone := RehydrateTrade(tr.Snapshot())
	if clone.ID() != tr.ID() || clone.Account() != tr.Account() || clone.SettlementDate() != tr.SettlementDate() {
		t.Fatal("snapshot/rehydrate mismatch")
	}
}
