package domain

import "time"

// InstructionStatus is a state in the settlement-instruction lifecycle.
type InstructionStatus string

// Instruction lifecycle states.
const (
	InstrPending   InstructionStatus = "PENDING"
	InstrSubmitted InstructionStatus = "SUBMITTED"
	InstrSettled   InstructionStatus = "SETTLED"
	InstrFailed    InstructionStatus = "FAILED"
)

// instrTransitions encodes the state machine; a FAILED instruction may be
// re-submitted (retry).
var instrTransitions = map[InstructionStatus]map[InstructionStatus]bool{
	InstrPending:   {InstrSubmitted: true},
	InstrSubmitted: {InstrSettled: true, InstrFailed: true},
	InstrFailed:    {InstrSubmitted: true},
	InstrSettled:   {},
}

func (s InstructionStatus) canTransitionTo(to InstructionStatus) bool {
	return instrTransitions[s][to]
}

// IsTerminal reports whether the status admits no further transitions.
func (s InstructionStatus) IsTerminal() bool { return len(instrTransitions[s]) == 0 }

// SettlementInstruction is the aggregate that drives one obligation through the
// settlement rail. It enforces the lifecycle and emits events.
type SettlementInstruction struct {
	id            string
	obligation    SettlementObligation
	status        InstructionStatus
	attempts      int
	failureReason string
	version       int
	createdAt     time.Time
	updatedAt     time.Time
	events        []Event
}

// NewInstruction creates a PENDING instruction for an obligation.
func NewInstruction(id string, ob SettlementObligation, now time.Time) *SettlementInstruction {
	i := &SettlementInstruction{
		id: id, obligation: ob, status: InstrPending, createdAt: now, updatedAt: now,
	}
	i.raise(InstructionCreated{
		baseEvent:      baseEvent{id, now},
		Account:        ob.Account,
		Symbol:         ob.Symbol,
		SettlementDate: ob.SettlementDate,
		NetQty:         ob.NetQty,
		NetCash:        ob.NetCash,
	})
	return i
}

func (i *SettlementInstruction) raise(e Event) { i.events = append(i.events, e) }

// PullEvents returns and clears buffered events (exactly-once publish).
func (i *SettlementInstruction) PullEvents() []Event {
	e := i.events
	i.events = nil
	return e
}

func (i *SettlementInstruction) transition(to InstructionStatus, now time.Time) error {
	if !i.status.canTransitionTo(to) {
		return ErrInvalidTransition
	}
	i.status = to
	i.updatedAt = now
	i.version++
	return nil
}

// Submit sends the instruction to the rail (PENDING or FAILED -> SUBMITTED).
func (i *SettlementInstruction) Submit(now time.Time) error {
	if err := i.transition(InstrSubmitted, now); err != nil {
		return err
	}
	i.attempts++
	i.failureReason = ""
	i.raise(InstructionSubmitted{baseEvent{i.id, now}, i.attempts})
	return nil
}

// Settle marks a submitted instruction as settled.
func (i *SettlementInstruction) Settle(now time.Time) error {
	if err := i.transition(InstrSettled, now); err != nil {
		return err
	}
	i.raise(InstructionSettled{baseEvent{i.id, now}})
	return nil
}

// Fail marks a submitted instruction as failed with a reason.
func (i *SettlementInstruction) Fail(reason string, now time.Time) error {
	if err := i.transition(InstrFailed, now); err != nil {
		return err
	}
	i.failureReason = reason
	i.raise(InstructionFailed{baseEvent{i.id, now}, reason, i.attempts})
	return nil
}

// ID returns the instruction id.
func (i *SettlementInstruction) ID() string { return i.id }

// Obligation returns the underlying settlement obligation.
func (i *SettlementInstruction) Obligation() SettlementObligation { return i.obligation }

// Status returns the current instruction status.
func (i *SettlementInstruction) Status() InstructionStatus { return i.status }

// Attempts returns the number of rail submission attempts.
func (i *SettlementInstruction) Attempts() int { return i.attempts }

// FailureReason returns the last failure reason (empty if none).
func (i *SettlementInstruction) FailureReason() string { return i.failureReason }

// Version returns the optimistic-concurrency version.
func (i *SettlementInstruction) Version() int { return i.version }

// CreatedAt returns the creation timestamp.
func (i *SettlementInstruction) CreatedAt() time.Time { return i.createdAt }

// UpdatedAt returns the last-update timestamp.
func (i *SettlementInstruction) UpdatedAt() time.Time { return i.updatedAt }

// InstructionSnapshot is a flat, copyable representation for persistence.
type InstructionSnapshot struct {
	ID            string
	Obligation    SettlementObligation
	Status        InstructionStatus
	Attempts      int
	FailureReason string
	Version       int
	CreatedAt     time.Time
	UpdatedAt     time.Time
}

// Snapshot returns a copyable snapshot.
func (i *SettlementInstruction) Snapshot() InstructionSnapshot {
	return InstructionSnapshot{
		ID: i.id, Obligation: i.obligation, Status: i.status, Attempts: i.attempts,
		FailureReason: i.failureReason, Version: i.version, CreatedAt: i.createdAt, UpdatedAt: i.updatedAt,
	}
}

// RehydrateInstruction reconstructs an instruction from a snapshot.
func RehydrateInstruction(s InstructionSnapshot) *SettlementInstruction {
	return &SettlementInstruction{
		id: s.ID, obligation: s.Obligation, status: s.Status, attempts: s.Attempts,
		failureReason: s.FailureReason, version: s.Version, createdAt: s.CreatedAt, updatedAt: s.UpdatedAt,
	}
}
