package transaction

import (
	"encoding/json"
	"errors"
	"strings"
	"time"
)

type CreateTransactionDTO struct {
	WalletID       string  `json:"wallet_id"`
	TargetWalletID string  `json:"target_wallet_id,omitempty"`
	UserID         string  `json:"-"`
	FamilyID       string  `json:"-"`
	Type           string  `json:"type"`
	Amount         float64 `json:"amount"`
	Description    *string `json:"description,omitempty"`
}

func (d *CreateTransactionDTO) Validate() error {
	switch d.Type {
	case "income", "expense":
		if strings.TrimSpace(d.WalletID) == "" {
			return errors.New("wallet_id is required")
		}
	case "allocation":
		if strings.TrimSpace(d.WalletID) == "" || strings.TrimSpace(d.TargetWalletID) == "" {
			return errors.New("both wallet_id and target_wallet_id are required for allocation")
		}
		if d.WalletID == d.TargetWalletID {
			return errors.New("source and target wallets must be different")
		}
	default:
		return errors.New("type must be one of: income, expense, allocation")
	}

	if d.Amount <= 0 {
		return errors.New("amount must be greater than 0")
	}
	return nil
}

type UpdateTransactionDTO struct {
	WalletID    string  `json:"wallet_id"`
	Type        string  `json:"type"`
	Amount      float64 `json:"amount"`
	Description *string `json:"description,omitempty"`
	UserID      string  `json:"-"`
	FamilyID    string  `json:"-"`
}

func (d *UpdateTransactionDTO) Validate() error {
	switch d.Type {
	case "income", "expense", "allocation":
	default:
		return errors.New("type must be one of: income, expense, allocation")
	}
	if d.Amount <= 0 {
		return errors.New("amount must be greater than 0")
	}
	return nil
}

type TransactionDTO struct {
	ID          string    `json:"id"`
	WalletID    string    `json:"wallet_id"`
	UserID      *string   `json:"user_id,omitempty"`
	Type        string    `json:"type"`
	Amount      float64   `json:"amount"`
	Description *string   `json:"description,omitempty"`
	CreatedAt   time.Time `json:"created_at"`
}

type CreateProposalDTO struct {
	WalletID            string          `json:"wallet_id"`
	ProposedBy          string          `json:"-"`
	Title               string          `json:"title"`
	Amount              float64         `json:"amount"`
	Description         string          `json:"description"`
	RequestType         string          `json:"request_type"`
	TargetTransactionID *string         `json:"target_transaction_id,omitempty"`
	Payload             json.RawMessage `json:"payload,omitempty"`
}

func (d *CreateProposalDTO) Validate() error {
	if strings.TrimSpace(d.WalletID) == "" {
		return errors.New("wallet_id is required")
	}
	d.Title = strings.TrimSpace(d.Title)
	if len(d.Title) < 3 || len(d.Title) > 100 {
		return errors.New("title must be between 3 and 100 characters")
	}
	if d.RequestType == "" {
		d.RequestType = "add_transaction"
	}
	switch d.RequestType {
	case "add_transaction":
		if d.Amount <= 0 {
			return errors.New("amount must be greater than 0")
		}
	case "edit_transaction", "delete_transaction":
		if d.TargetTransactionID == nil || strings.TrimSpace(*d.TargetTransactionID) == "" {
			return errors.New("target_transaction_id is required")
		}
	default:
		return errors.New("request_type must be one of: add_transaction, edit_transaction, delete_transaction")
	}
	return nil
}

type ProposalDTO struct {
	ID                  string          `json:"id"`
	WalletID            string          `json:"wallet_id"`
	ProposedBy          *string         `json:"proposed_by,omitempty"`
	Title               string          `json:"title"`
	Amount              float64         `json:"amount"`
	Description         string          `json:"description"`
	Status              string          `json:"status"`
	RequestType         string          `json:"request_type"`
	TargetTransactionID *string         `json:"target_transaction_id,omitempty"`
	Payload             json.RawMessage `json:"payload,omitempty"`
	ReviewedBy          *string         `json:"reviewed_by,omitempty"`
	ReviewedAt          *time.Time      `json:"reviewed_at,omitempty"`
	CreatedAt           time.Time       `json:"created_at"`
}
