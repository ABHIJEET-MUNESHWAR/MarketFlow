package domain

import (
	"strconv"
	"testing"
	"time"
)

// BenchmarkNetTrades measures multilateral netting over many trades (O(n log n)).
func BenchmarkNetTrades(b *testing.B) {
	now := time.Now()
	sym, _ := ParseSymbol("AAPL")
	price, _ := ParseMoney("100.00")
	qty, _ := ParseQuantity("1")
	trades := make([]*Trade, 1000)
	for i := range trades {
		acct := "acct-" + strconv.Itoa(i%50)
		side := SideBuy
		if i%2 == 0 {
			side = SideSell
		}
		tr, _ := NewTrade("t"+strconv.Itoa(i), acct, sym, side, qty, price, "2026-07-20", now)
		trades[i] = tr
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = NetTrades(trades)
	}
}

// BenchmarkMulQuantity measures the overflow-safe notional multiply (O(1)).
func BenchmarkMulQuantity(b *testing.B) {
	px, _ := ParseMoney("12345.6789")
	qty, _ := ParseQuantity("987.654")
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := px.MulQuantity(qty); err != nil {
			b.Fatal(err)
		}
	}
}
