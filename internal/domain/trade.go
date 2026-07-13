package domain

import (
	"regexp"
	"strings"
	"time"
)

// Side is the direction of a trade from the account's perspective.
type Side string

// Trade sides.
const (
	SideBuy  Side = "BUY"
	SideSell Side = "SELL"
)

// ParseSide validates and normalises a side string.
func ParseSide(s string) (Side, error) {
	switch Side(strings.ToUpper(strings.TrimSpace(s))) {
	case SideBuy:
		return SideBuy, nil
	case SideSell:
		return SideSell, nil
	default:
		return "", ErrInvalidSide
	}
}

// Symbol is a validated ticker (1-8 uppercase letters).
type Symbol string

// ParseSymbol validates and normalises a ticker symbol.
func ParseSymbol(s string) (Symbol, error) {
	u := strings.ToUpper(strings.TrimSpace(s))
	if len(u) < 1 || len(u) > 8 {
		return "", ErrInvalidSymbol
	}
	for _, r := range u {
		if r < 'A' || r > 'Z' {
			return "", ErrInvalidSymbol
		}
	}
	return Symbol(u), nil
}

var dateRe = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)

// Trade is an executed trade awaiting settlement, viewed from one account.
type Trade struct {
	id             string
	account        string
	symbol         Symbol
	side           Side
	quantity       Quantity
	price          Money
	settlementDate string
	createdAt      time.Time
}

// NewTrade validates its inputs and constructs a trade.
func NewTrade(id, account string, symbol Symbol, side Side, qty Quantity, price Money, settlementDate string, now time.Time) (*Trade, error) {
	if strings.TrimSpace(id) == "" {
		return nil, ErrEmptyID
	}
	if strings.TrimSpace(account) == "" {
		return nil, ErrEmptyAccount
	}
	if symbol == "" {
		return nil, ErrInvalidSymbol
	}
	if side != SideBuy && side != SideSell {
		return nil, ErrInvalidSide
	}
	if !qty.IsPositive() {
		return nil, ErrInvalidQuantity
	}
	if price <= 0 {
		return nil, ErrInvalidPrice
	}
	if !dateRe.MatchString(settlementDate) {
		return nil, ErrInvalidDate
	}
	return &Trade{
		id: id, account: account, symbol: symbol, side: side,
		quantity: qty, price: price, settlementDate: settlementDate, createdAt: now,
	}, nil
}

// ID returns the trade id.
func (t *Trade) ID() string { return t.id }

// Account returns the owning account.
func (t *Trade) Account() string { return t.account }

// Symbol returns the ticker.
func (t *Trade) Symbol() Symbol { return t.symbol }

// Side returns the trade side.
func (t *Trade) Side() Side { return t.side }

// Quantity returns the traded quantity.
func (t *Trade) Quantity() Quantity { return t.quantity }

// Price returns the per-share price.
func (t *Trade) Price() Money { return t.price }

// SettlementDate returns the settlement date (YYYY-MM-DD).
func (t *Trade) SettlementDate() string { return t.settlementDate }

// CreatedAt returns the ingestion timestamp.
func (t *Trade) CreatedAt() time.Time { return t.createdAt }

// SignedQty is +quantity for a buy and -quantity for a sell (securities leg).
func (t *Trade) SignedQty() Quantity {
	if t.side == SideSell {
		return t.quantity.Neg()
	}
	return t.quantity
}

// CashLeg is the signed cash impact for the account: a buy pays (negative), a
// sell receives (positive).
func (t *Trade) CashLeg() (Money, error) {
	notional, err := t.price.MulQuantity(t.quantity)
	if err != nil {
		return 0, err
	}
	if t.side == SideBuy {
		return notional.Neg(), nil
	}
	return notional, nil
}

// TradeSnapshot is a flat, copyable representation for persistence.
type TradeSnapshot struct {
	ID             string
	Account        string
	Symbol         Symbol
	Side           Side
	Quantity       Quantity
	Price          Money
	SettlementDate string
	CreatedAt      time.Time
}

// Snapshot returns a copyable snapshot.
func (t *Trade) Snapshot() TradeSnapshot {
	return TradeSnapshot{
		ID: t.id, Account: t.account, Symbol: t.symbol, Side: t.side,
		Quantity: t.quantity, Price: t.price, SettlementDate: t.settlementDate, CreatedAt: t.createdAt,
	}
}

// RehydrateTrade reconstructs a trade from a snapshot.
func RehydrateTrade(s TradeSnapshot) *Trade {
	return &Trade{
		id: s.ID, account: s.Account, symbol: s.Symbol, side: s.Side,
		quantity: s.Quantity, price: s.Price, settlementDate: s.SettlementDate, createdAt: s.CreatedAt,
	}
}
