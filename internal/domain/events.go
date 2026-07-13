package domain

import "time"

// Event is a domain event emitted by aggregates (write side of CQRS).
type Event interface {
	AggregateID() string
	EventName() string
	OccurredAt() time.Time
}

type baseEvent struct {
	id string
	at time.Time
}

func (b baseEvent) AggregateID() string   { return b.id }
func (b baseEvent) OccurredAt() time.Time { return b.at }

// TradeIngested is emitted when a trade is accepted for settlement.
type TradeIngested struct {
	baseEvent
	Account        string
	Symbol         string
	SettlementDate string
}

// EventName implements Event.
func (TradeIngested) EventName() string { return "TradeIngested" }

// InstructionCreated is emitted when a netted settlement instruction is created.
type InstructionCreated struct {
	baseEvent
	Account        string
	Symbol         string
	SettlementDate string
	NetQty         Quantity
	NetCash        Money
}

// EventName implements Event.
func (InstructionCreated) EventName() string { return "InstructionCreated" }

// InstructionSubmitted is emitted when an instruction is sent to the rail.
type InstructionSubmitted struct {
	baseEvent
	Attempt int
}

// EventName implements Event.
func (InstructionSubmitted) EventName() string { return "InstructionSubmitted" }

// InstructionSettled is emitted when settlement succeeds.
type InstructionSettled struct{ baseEvent }

// EventName implements Event.
func (InstructionSettled) EventName() string { return "InstructionSettled" }

// InstructionFailed is emitted when settlement fails.
type InstructionFailed struct {
	baseEvent
	Reason  string
	Attempt int
}

// EventName implements Event.
func (InstructionFailed) EventName() string { return "InstructionFailed" }
