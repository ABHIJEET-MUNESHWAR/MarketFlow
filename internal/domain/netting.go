package domain

import "sort"

// SettlementObligation is the netted result for one (settlement date, account,
// symbol): a signed net securities quantity and a signed net cash leg.
type SettlementObligation struct {
	SettlementDate string
	Account        string
	Symbol         string
	NetQty         Quantity
	NetCash        Money
}

// Key returns a stable identity for the obligation.
func (o SettlementObligation) Key() string {
	return o.SettlementDate + "|" + o.Account + "|" + o.Symbol
}

// IsFlat reports whether the obligation nets to zero on both legs (nothing to
// settle).
func (o SettlementObligation) IsFlat() bool { return o.NetQty == 0 && o.NetCash == 0 }

// NetTrades performs multilateral netting: it collapses many trades into one
// obligation per (settlement date, account, symbol), summing the signed
// securities quantity and the signed cash legs. Pure and deterministic — the
// output is sorted by obligation key.
func NetTrades(trades []*Trade) []SettlementObligation {
	type bucket struct {
		meta SettlementObligation
		qty  Quantity
		cash Money
	}
	buckets := make(map[string]*bucket)
	for _, t := range trades {
		key := t.SettlementDate() + "|" + t.Account() + "|" + string(t.Symbol())
		b := buckets[key]
		if b == nil {
			b = &bucket{meta: SettlementObligation{
				SettlementDate: t.SettlementDate(),
				Account:        t.Account(),
				Symbol:         string(t.Symbol()),
			}}
			buckets[key] = b
		}
		b.qty += t.SignedQty()
		if cl, err := t.CashLeg(); err == nil {
			b.cash += cl
		}
	}
	out := make([]SettlementObligation, 0, len(buckets))
	for _, b := range buckets {
		b.meta.NetQty = b.qty
		b.meta.NetCash = b.cash
		out = append(out, b.meta)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Key() < out[j].Key() })
	return out
}
