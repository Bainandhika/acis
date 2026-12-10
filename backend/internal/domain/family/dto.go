package family

import (
	"errors"
	"strings"
	"time"
)

type CreateFamilyReq struct {
	Name string `json:"name"`
}

func (r *CreateFamilyReq) Validate() error {
	r.Name = strings.TrimSpace(r.Name)
	if len(r.Name) < 2 || len(r.Name) > 255 {
		return errors.New("family name must be between 2 and 255 characters")
	}
	return nil
}

type JoinFamilyReq struct {
	InviteCode string `json:"invite_code"`
}

func (r *JoinFamilyReq) Validate() error {
	r.InviteCode = strings.ToUpper(strings.TrimSpace(r.InviteCode))
	if len(r.InviteCode) != 6 {
		return errors.New("invite_code must be exactly 6 characters")
	}
	return nil
}

type UpdateFamilySettingsReq struct{}

type UpdateFamilyReq struct {
	Name string `json:"name"`
}

func (r *UpdateFamilyReq) Validate() error {
	r.Name = strings.TrimSpace(r.Name)
	if len(r.Name) < 2 || len(r.Name) > 255 {
		return errors.New("family name must be between 2 and 255 characters")
	}
	return nil
}

type CreateWalletReq struct {
	Name           string  `json:"name"`
	Description    *string `json:"description"`
	InitialBalance float64 `json:"initial_balance"`
	MinimumLimit   float64 `json:"minimum_limit"`
}

func (r *CreateWalletReq) Validate() error {
	r.Name = strings.TrimSpace(r.Name)
	if len(r.Name) < 2 || len(r.Name) > 255 {
		return errors.New("wallet name must be between 2 and 255 characters")
	}
	if r.InitialBalance < 0 {
		return errors.New("initial_balance cannot be negative")
	}
	if r.MinimumLimit < 0 {
		return errors.New("minimum_limit cannot be negative")
	}
	return nil
}

type UpdateWalletReq struct {
	Name           string  `json:"name"`
	Description    *string `json:"description"`
	CurrentBalance float64 `json:"current_balance"`
	MinimumLimit   float64 `json:"minimum_limit"`
}

func (r *UpdateWalletReq) Validate() error {
	r.Name = strings.TrimSpace(r.Name)
	if len(r.Name) < 2 || len(r.Name) > 255 {
		return errors.New("wallet name must be between 2 and 255 characters")
	}
	if r.CurrentBalance < 0 {
		return errors.New("current_balance cannot be negative")
	}
	if r.MinimumLimit < 0 {
		return errors.New("minimum_limit cannot be negative")
	}
	return nil
}

type FamilyMemberDTO struct {
	ID       string    `json:"id"`
	UserID   string    `json:"user_id"`
	UserName string    `json:"user_name,omitempty"`
	Role     string    `json:"role"`
	JoinedAt time.Time `json:"joined_at"`
}

type FamilyDTO struct {
	ID            string            `json:"id"`
	Name          string            `json:"name"`
	InviteCode    string            `json:"invite_code"`
	WalletCounter int               `json:"wallet_counter"`
	CreatedBy     *string           `json:"created_by,omitempty"`
	Members       []FamilyMemberDTO `json:"members,omitempty"`
	CreatedAt     time.Time         `json:"created_at"`
}

type WalletDTO struct {
	ID             string    `json:"id"`
	ShortID        string    `json:"short_id"`
	FamilyID       string    `json:"family_id"`
	Name           string    `json:"name"`
	Description    *string   `json:"description,omitempty"`
	InitialBalance float64   `json:"initial_balance"`
	CurrentBalance float64   `json:"current_balance"`
	MinimumLimit   float64   `json:"minimum_limit"`
	CreatedAt      time.Time `json:"created_at"`
}
