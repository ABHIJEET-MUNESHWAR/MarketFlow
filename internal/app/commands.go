package app

import (
	"time"

	"github.com/ABHIJEET-MUNESHWAR/marketflow/internal/domain"
)

// IngestTradeCommand is the write-side input to accept a trade for settlement.
type IngestTradeCommand struct {
	Account        string
	Symbol         string
	Side           string
	Quantity       string
	Price          string
	SettlementDate string
	IdempotencyKey string
}

// IngestTradeResult is the outcome of ingesting a trade.
type IngestTradeResult struct {
	TradeID    string
	Idempotent bool
}

// RunSettlementCommand triggers a settlement batch for a settlement date.
type RunSettlementCommand struct {
	SettlementDate string
}

// InstructionResult is a per-instruction outcome inside a batch.
type InstructionResult struct {
	InstructionID string
	Account       string
	Symbol        string
	Status        string
	FailureReason string
	Attempts      int
}

// SettlementBatchResult summarises a settlement batch.
type SettlementBatchResult struct {
	SettlementDate string
	Obligations    int
	Instructions   int
	Settled        int
	Failed         int
	Results        []InstructionResult
}

// ObligationView is a netting-preview row.
type ObligationView struct {
	Account        string
	Symbol         string
	SettlementDate string
	NetQty         string
	NetCash        string
}

// InstructionView is the read-side projection of an instruction.
type InstructionView struct {
	ID             string
	Account        string
	Symbol         string
	SettlementDate string
	Status         string
	NetQty         string
	NetCash        string
	Attempts       int
	FailureReason  string
	Version        int
	CreatedAt      time.Time
	UpdatedAt      time.Time
}

// BreakView is an advisory settlement-break prediction.
type BreakView struct {
	InstructionID string
	Probability   float64
	Reason        string
}

func obligationView(o domain.SettlementObligation) ObligationView {
	return ObligationView{
		Account:        o.Account,
		Symbol:         o.Symbol,
		SettlementDate: o.SettlementDate,
		NetQty:         o.NetQty.String(),
		NetCash:        o.NetCash.String(),
	}
}

func instructionView(i *domain.SettlementInstruction) InstructionView {
	ob := i.Obligation()
	return InstructionView{
		ID:             i.ID(),
		Account:        ob.Account,
		Symbol:         ob.Symbol,
		SettlementDate: ob.SettlementDate,
		Status:         string(i.Status()),
		NetQty:         ob.NetQty.String(),
		NetCash:        ob.NetCash.String(),
		Attempts:       i.Attempts(),
		FailureReason:  i.FailureReason(),
		Version:        i.Version(),
		CreatedAt:      i.CreatedAt(),
		UpdatedAt:      i.UpdatedAt(),
	}
}
