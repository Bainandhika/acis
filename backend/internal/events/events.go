package events

import (
	"encoding/json"
	"time"
)

const (
	TopicEvents    = "acis.events.v1"
	TopicEventsDLQ = "acis.events.dlq.v1"

	EventWalletLowBalance = "wallet.low_balance"
	EventProposalCreated  = "proposal.created"
	EventProposalApproved = "proposal.approved"
	EventProposalRejected = "proposal.rejected"
)

// DomainEvent is the canonical envelope published by acis_api Outbox relay
// and consumed by acis_worker from Apache Kafka (partitioned by FamilyID).
type DomainEvent struct {
	EventID    string          `json:"event_id"`
	EventType  string          `json:"event_type"`
	FamilyID   string          `json:"family_id"`
	ActorID    string          `json:"actor_id,omitempty"`
	TraceID    string          `json:"trace_id,omitempty"`
	OccurredAt time.Time       `json:"occurred_at"`
	Payload    json.RawMessage `json:"payload"`
}

// LowBalancePayload is emitted when a wallet balance crosses below minimum_limit.
type LowBalancePayload struct {
	WalletID       string  `json:"wallet_id"`
	ShortID        string  `json:"short_id"`
	WalletName     string  `json:"wallet_name"`
	CurrentBalance float64 `json:"current_balance"`
	MinimumLimit   float64 `json:"minimum_limit"`
}

// ProposalEventPayload is emitted on proposal.created, proposal.approved, and proposal.rejected.
type ProposalEventPayload struct {
	ProposalID  string  `json:"proposal_id"`
	Title       string  `json:"title"`
	RequestType string  `json:"request_type"`
	Amount      float64 `json:"amount"`
	Description string  `json:"description"`
	ProposedBy  string  `json:"proposed_by,omitempty"`
	ReviewerID  string  `json:"reviewer_id,omitempty"`
}

// DLQEnvelope wraps poison-pill Kafka messages routed to acis.events.dlq.v1.
type DLQEnvelope struct {
	EventID       string    `json:"event_id,omitempty"`
	RawPayload    string    `json:"raw_payload"`
	FailureReason string    `json:"failure_reason"`
	RetryCount    int       `json:"retry_count"`
	FailedAt      time.Time `json:"failed_at"`
}
