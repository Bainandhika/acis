package transaction

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"

	"github.com/Bainandhika/acis/backend/internal/domain/family"
	"github.com/Bainandhika/acis/backend/internal/events"
	"github.com/Bainandhika/acis/backend/internal/infrastructure/database"
	"github.com/Bainandhika/acis/backend/internal/infrastructure/notification"
	"github.com/Bainandhika/acis/backend/internal/shared/cache"
	"github.com/Bainandhika/acis/backend/internal/shared/money"
	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
)

// OutboxNotifier wakes the outbox poller after an atomic DB commit.
type OutboxNotifier interface {
	Notify()
}

type TransactionService interface {
	CreateDirectTransaction(ctx context.Context, req CreateTransactionDTO) (*TransactionDTO, error)
	UpdateTransaction(ctx context.Context, txID string, req UpdateTransactionDTO) (*TransactionDTO, error)
	DeleteTransaction(ctx context.Context, txID string, familyID string) error
	GetTransactions(ctx context.Context, familyID string, year int, month int) ([]TransactionDTO, error)
	CreateProposal(ctx context.Context, req CreateProposalDTO) (*ProposalDTO, error)
	GetProposals(ctx context.Context, familyID string) ([]ProposalDTO, error)
	ApproveProposal(ctx context.Context, proposalID string, reviewerID string) error
	RejectProposal(ctx context.Context, proposalID string, reviewerID string) error
}

type transactionService struct {
	repo       TransactionRepository
	outboxRepo notification.OutboxRepository
	db         *database.AppDB
	redisCache *cache.RedisCache
	notifier   OutboxNotifier
}

func NewService(
	repo TransactionRepository,
	outboxRepo notification.OutboxRepository,
	db *database.AppDB,
	redisCache *cache.RedisCache,
	notifier OutboxNotifier,
) TransactionService {
	return &transactionService{
		repo:       repo,
		outboxRepo: outboxRepo,
		db:         db,
		redisCache: redisCache,
		notifier:   notifier,
	}
}

func (s *transactionService) notifyOutbox() {
	if s.notifier != nil {
		s.notifier.Notify()
	}
}

func (s *transactionService) invalidateWallets(ctx context.Context, familyID string) {
	if s.redisCache != nil && familyID != "" {
		s.redisCache.Delete(ctx, family.WalletsCacheKey(familyID))
	}
}

// maybeEnqueueLowBalance emits wallet.low_balance ONLY when balance crosses from above minimum_limit to at/below it.
func (s *transactionService) maybeEnqueueLowBalance(ctx context.Context, exec notification.DBExecutor, wallet *Wallet, oldCents, newCents int64) bool {
	if s.outboxRepo == nil || wallet == nil {
		return false
	}
	minCents := money.ToCents(wallet.MinimumLimit)
	if minCents <= 0 || oldCents <= minCents || newCents > minCents {
		return false
	}

	payload := events.LowBalancePayload{
		WalletID:       wallet.ID,
		WalletName:     wallet.Name,
		CurrentBalance: money.FromCents(newCents),
		MinimumLimit:   money.FromCents(minCents),
	}
	if err := s.outboxRepo.EnqueueTx(ctx, exec, events.EventWalletLowBalance, wallet.FamilyID, payload); err != nil {
		slog.Warn("Failed to enqueue low balance outbox event", slog.Any("error", err), slog.String("wallet_id", wallet.ID))
		return false
	}
	return true
}

func (s *transactionService) CreateDirectTransaction(ctx context.Context, req CreateTransactionDTO) (*TransactionDTO, error) {
	amountCents := money.ToCents(req.Amount)
	if amountCents <= 0 {
		return nil, errors.New("amount must be greater than 0")
	}

	record := &Transaction{
		ID:          uuid.NewString(),
		WalletID:    req.WalletID,
		FamilyID:    req.FamilyID,
		CreatedBy:   &req.UserID,
		Type:        req.Type,
		Amount:      money.FromCents(amountCents),
		Description: req.Description,
	}

	var outboxEnqueued bool
	err := s.db.WithUserContext(ctx, func(tx *sqlx.Tx) error {
		switch req.Type {
		case "income":
			if req.WalletID == "" {
				return errors.New("wallet id is required for income")
			}
			wallet, err := s.repo.GetWalletForUpdate(ctx, tx, req.WalletID)
			if err != nil || wallet == nil {
				return errors.New("wallet not found")
			}
			newCents := money.ToCents(wallet.CurrentBalance) + amountCents
			if err := s.repo.UpdateWalletBalance(ctx, tx, wallet.ID, money.FromCents(newCents)); err != nil {
				return errors.New("failed to update wallet balance")
			}
			record.FamilyID = wallet.FamilyID

		case "allocation":
			if req.WalletID == "" || req.TargetWalletID == "" {
				return errors.New("both source and target wallet ids are required for allocation")
			}
			if req.WalletID == req.TargetWalletID {
				return errors.New("source and target wallets must be different")
			}

			// Deterministic lexical lock ordering prevents PostgreSQL deadlocks under concurrent transfers.
			firstID, secondID := req.WalletID, req.TargetWalletID
			if firstID > secondID {
				firstID, secondID = secondID, firstID
			}
			firstW, err := s.repo.GetWalletForUpdate(ctx, tx, firstID)
			if err != nil || firstW == nil {
				return errors.New("wallet not found")
			}
			secondW, err := s.repo.GetWalletForUpdate(ctx, tx, secondID)
			if err != nil || secondW == nil {
				return errors.New("wallet not found")
			}

			srcWallet, dstWallet := firstW, secondW
			if req.WalletID != firstID {
				srcWallet, dstWallet = secondW, firstW
			}

			if srcWallet.FamilyID != dstWallet.FamilyID {
				return errors.New("cannot allocate funds between different families")
			}

			oldSrcCents := money.ToCents(srcWallet.CurrentBalance)
			if oldSrcCents < amountCents {
				return errors.New("insufficient balance in source wallet for allocation")
			}
			newSrcCents := oldSrcCents - amountCents
			newDstCents := money.ToCents(dstWallet.CurrentBalance) + amountCents

			if err := s.repo.UpdateWalletBalance(ctx, tx, srcWallet.ID, money.FromCents(newSrcCents)); err != nil {
				return errors.New("failed to deduct source wallet balance")
			}
			if err := s.repo.UpdateWalletBalance(ctx, tx, dstWallet.ID, money.FromCents(newDstCents)); err != nil {
				return errors.New("failed to credit destination wallet balance")
			}
			if s.maybeEnqueueLowBalance(ctx, tx, srcWallet, oldSrcCents, newSrcCents) {
				outboxEnqueued = true
			}
			record.FamilyID = srcWallet.FamilyID

		case "expense":
			if req.WalletID == "" {
				return errors.New("wallet id is required for expense")
			}
			wallet, err := s.repo.GetWalletForUpdate(ctx, tx, req.WalletID)
			if err != nil || wallet == nil {
				return errors.New("wallet not found")
			}
			oldCents := money.ToCents(wallet.CurrentBalance)
			if oldCents < amountCents {
				return errors.New("insufficient wallet balance")
			}
			newCents := oldCents - amountCents
			if err := s.repo.UpdateWalletBalance(ctx, tx, wallet.ID, money.FromCents(newCents)); err != nil {
				return errors.New("failed to update wallet balance")
			}
			if s.maybeEnqueueLowBalance(ctx, tx, wallet, oldCents, newCents) {
				outboxEnqueued = true
			}
			record.FamilyID = wallet.FamilyID

		default:
			return errors.New("invalid transaction type")
		}

		if err := s.repo.CreateTransaction(ctx, tx, record); err != nil {
			return errors.New("failed to record transaction")
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	s.invalidateWallets(ctx, record.FamilyID)
	if outboxEnqueued {
		s.notifyOutbox()
	}

	return &TransactionDTO{
		ID:          record.ID,
		WalletID:    record.WalletID,
		UserID:      record.CreatedBy,
		Type:        record.Type,
		Amount:      record.Amount,
		Description: record.Description,
		CreatedAt:   record.CreatedAt,
	}, nil
}

func (s *transactionService) UpdateTransaction(ctx context.Context, txID string, req UpdateTransactionDTO) (*TransactionDTO, error) {
	newAmountCents := money.ToCents(req.Amount)
	if newAmountCents <= 0 {
		return nil, errors.New("amount must be greater than 0")
	}

	var record *Transaction
	var familyID string
	var outboxEnqueued bool

	err := s.db.WithUserContext(ctx, func(tx *sqlx.Tx) error {
		var err error
		record, err = s.repo.GetTransactionByID(ctx, txID)
		if err != nil || record == nil {
			return errors.New("transaction not found")
		}
		if record.WalletID == "" {
			return errors.New("wallet id is required")
		}

		wallet, err := s.repo.GetWalletForUpdate(ctx, tx, record.WalletID)
		if err != nil || wallet == nil || (req.FamilyID != "" && wallet.FamilyID != req.FamilyID) {
			return errors.New("associated wallet not found")
		}
		familyID = wallet.FamilyID

		oldWalletCents := money.ToCents(wallet.CurrentBalance)
		oldTxCents := money.ToCents(record.Amount)

		var restoredCents int64
		switch record.Type {
		case "expense", "allocation":
			restoredCents = oldWalletCents + oldTxCents
		case "income":
			restoredCents = oldWalletCents - oldTxCents
		default:
			restoredCents = oldWalletCents
		}

		var newCents int64
		switch req.Type {
		case "expense", "allocation":
			if restoredCents < newAmountCents {
				return errors.New("insufficient wallet balance for update")
			}
			newCents = restoredCents - newAmountCents
		case "income":
			newCents = restoredCents + newAmountCents
		default:
			return errors.New("invalid transaction type")
		}

		if err := s.repo.UpdateWalletBalance(ctx, tx, wallet.ID, money.FromCents(newCents)); err != nil {
			return errors.New("failed to update wallet balance")
		}
		if err := s.repo.UpdateTransactionRecord(ctx, tx, txID, req.Type, money.FromCents(newAmountCents), req.Description); err != nil {
			return errors.New("failed to update transaction record")
		}
		if s.maybeEnqueueLowBalance(ctx, tx, wallet, oldWalletCents, newCents) {
			outboxEnqueued = true
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	s.invalidateWallets(ctx, familyID)
	if outboxEnqueued {
		s.notifyOutbox()
	}

	return &TransactionDTO{
		ID:          txID,
		WalletID:    record.WalletID,
		UserID:      record.CreatedBy,
		Type:        req.Type,
		Amount:      money.FromCents(newAmountCents),
		Description: req.Description,
		CreatedAt:   record.CreatedAt,
	}, nil
}

func (s *transactionService) DeleteTransaction(ctx context.Context, txID string, familyID string) error {
	var resolvedFamilyID string
	err := s.db.WithUserContext(ctx, func(tx *sqlx.Tx) error {
		record, err := s.repo.GetTransactionByID(ctx, txID)
		if err != nil || record == nil {
			return errors.New("transaction not found")
		}
		if record.WalletID == "" {
			return errors.New("associated wallet not found")
		}

		wallet, err := s.repo.GetWalletForUpdate(ctx, tx, record.WalletID)
		if err != nil || wallet == nil || (familyID != "" && wallet.FamilyID != familyID) {
			return errors.New("associated wallet not found")
		}
		resolvedFamilyID = wallet.FamilyID

		oldCents := money.ToCents(wallet.CurrentBalance)
		txCents := money.ToCents(record.Amount)
		var newCents int64
		switch record.Type {
		case "expense", "allocation":
			newCents = oldCents + txCents
		case "income":
			newCents = oldCents - txCents
		default:
			newCents = oldCents
		}

		if err := s.repo.UpdateWalletBalance(ctx, tx, wallet.ID, money.FromCents(newCents)); err != nil {
			return errors.New("failed to restore wallet balance")
		}
		if err := s.repo.DeleteTransaction(ctx, tx, txID); err != nil {
			return errors.New("failed to delete transaction")
		}
		return nil
	})
	if err != nil {
		return err
	}

	s.invalidateWallets(ctx, resolvedFamilyID)
	return nil
}

func (s *transactionService) GetTransactions(ctx context.Context, familyID string, year int, month int) ([]TransactionDTO, error) {
	records, err := s.repo.GetTransactionsByFamilyIDAndPeriod(ctx, familyID, year, month)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch transactions: %w", err)
	}

	dtos := make([]TransactionDTO, 0, len(records))
	for _, r := range records {
		dtos = append(dtos, TransactionDTO{
			ID:          r.ID,
			WalletID:    r.WalletID,
			UserID:      r.CreatedBy,
			Type:        r.Type,
			Amount:      r.Amount,
			Description: r.Description,
			CreatedAt:   r.CreatedAt,
		})
	}
	return dtos, nil
}

func (s *transactionService) GetProposals(ctx context.Context, familyID string) ([]ProposalDTO, error) {
	records, err := s.repo.GetProposalsByFamilyID(ctx, familyID)
	if err != nil {
		return nil, errors.New("failed to fetch proposals")
	}

	dtos := make([]ProposalDTO, 0, len(records))
	for _, r := range records {
		title := ""
		if r.Title != nil {
			title = *r.Title
		}
		var payload json.RawMessage
		if r.Payload != nil && *r.Payload != "" {
			payload = json.RawMessage(*r.Payload)
		}
		dtos = append(dtos, ProposalDTO{
			ID:                  r.ID,
			WalletID:            r.WalletID,
			ProposedBy:          r.ProposedBy,
			Title:               title,
			Amount:              r.Amount,
			Description:         r.Description,
			Status:              r.Status,
			RequestType:         r.RequestType,
			TargetTransactionID: r.TargetTransactionID,
			Payload:             payload,
			ReviewedBy:          r.ReviewedBy,
			ReviewedAt:          r.ReviewedAt,
			CreatedAt:           r.CreatedAt,
		})
	}
	return dtos, nil
}

func (s *transactionService) CreateProposal(ctx context.Context, req CreateProposalDTO) (*ProposalDTO, error) {
	var payloadStr *string
	if len(req.Payload) > 0 {
		str := string(req.Payload)
		payloadStr = &str
	}

	reqType := req.RequestType
	if reqType == "" {
		reqType = "add_transaction"
	}

	prop := &Proposal{
		ID:                  uuid.NewString(),
		WalletID:            req.WalletID,
		ProposedBy:          &req.ProposedBy,
		Title:               &req.Title,
		Amount:              money.FromCents(money.ToCents(req.Amount)),
		Description:         req.Description,
		Status:              "pending",
		RequestType:         reqType,
		TargetTransactionID: req.TargetTransactionID,
		Payload:             payloadStr,
	}

	err := s.db.WithUserContext(ctx, func(tx *sqlx.Tx) error {
		wallet, err := s.repo.GetWalletForUpdate(ctx, tx, req.WalletID)
		if err != nil || wallet == nil {
			return errors.New("wallet not found")
		}
		if err := s.repo.CreateProposal(ctx, tx, prop); err != nil {
			return errors.New("failed to create proposal")
		}
		if s.outboxRepo != nil {
			evPayload := events.ProposalEventPayload{
				ProposalID:  prop.ID,
				Title:       req.Title,
				RequestType: reqType,
				Amount:      prop.Amount,
				Description: prop.Description,
				ProposedBy:  req.ProposedBy,
			}
			if err := s.outboxRepo.EnqueueTx(ctx, tx, events.EventProposalCreated, wallet.FamilyID, evPayload); err != nil {
				slog.Warn("Failed to enqueue proposal.created outbox event", slog.Any("error", err))
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	s.notifyOutbox()

	return &ProposalDTO{
		ID:                  prop.ID,
		WalletID:            prop.WalletID,
		ProposedBy:          prop.ProposedBy,
		Title:               req.Title,
		Amount:              prop.Amount,
		Description:         prop.Description,
		Status:              prop.Status,
		RequestType:         prop.RequestType,
		TargetTransactionID: prop.TargetTransactionID,
		Payload:             req.Payload,
		CreatedAt:           prop.CreatedAt,
	}, nil
}

func (s *transactionService) ApproveProposal(ctx context.Context, proposalID string, reviewerID string) error {
	var familyID string
	var balanceMutated bool

	err := s.db.WithUserContext(ctx, func(tx *sqlx.Tx) error {
		proposal, err := s.repo.GetProposalForUpdate(ctx, tx, proposalID)
		if err != nil || proposal == nil {
			return errors.New("proposal not found")
		}
		if proposal.Status != "pending" {
			return fmt.Errorf("proposal already processed with status: %s", proposal.Status)
		}

		switch proposal.RequestType {
		case "delete_transaction":
			if proposal.TargetTransactionID == nil {
				return errors.New("target transaction id is required for delete request")
			}
			targetTx, err := s.repo.GetTransactionByID(ctx, *proposal.TargetTransactionID)
			if err != nil || targetTx == nil {
				return errors.New("target transaction not found")
			}
			wallet, err := s.repo.GetWalletForUpdate(ctx, tx, targetTx.WalletID)
			if err != nil || wallet == nil {
				return errors.New("wallet not found")
			}
			familyID = wallet.FamilyID
			oldCents := money.ToCents(wallet.CurrentBalance)
			txCents := money.ToCents(targetTx.Amount)
			var newCents int64
			switch targetTx.Type {
			case "expense":
				newCents = oldCents + txCents
			case "income":
				newCents = oldCents - txCents
			default:
				newCents = oldCents
			}
			if err := s.repo.UpdateWalletBalance(ctx, tx, wallet.ID, money.FromCents(newCents)); err != nil {
				return errors.New("failed to restore wallet balance")
			}
			if err := s.repo.DeleteTransaction(ctx, tx, targetTx.ID); err != nil {
				return errors.New("failed to delete target transaction")
			}
			balanceMutated = true

		case "edit_transaction":
			if proposal.TargetTransactionID == nil {
				return errors.New("target transaction id is required for edit request")
			}
			targetTx, err := s.repo.GetTransactionByID(ctx, *proposal.TargetTransactionID)
			if err != nil || targetTx == nil {
				return errors.New("target transaction not found")
			}
			wallet, err := s.repo.GetWalletForUpdate(ctx, tx, targetTx.WalletID)
			if err != nil || wallet == nil {
				return errors.New("wallet not found")
			}
			familyID = wallet.FamilyID

			var editData struct {
				Type        string  `json:"type"`
				Amount      float64 `json:"amount"`
				Description string  `json:"description"`
			}
			if proposal.Payload != nil && *proposal.Payload != "" {
				_ = json.Unmarshal([]byte(*proposal.Payload), &editData)
			}
			if editData.Type == "" {
				editData.Type = targetTx.Type
			}
			if editData.Amount <= 0 {
				editData.Amount = proposal.Amount
			}
			if editData.Description == "" {
				editData.Description = proposal.Description
			}

			oldCents := money.ToCents(wallet.CurrentBalance)
			oldTxCents := money.ToCents(targetTx.Amount)
			newTxCents := money.ToCents(editData.Amount)

			var restoredCents int64
			switch targetTx.Type {
			case "expense":
				restoredCents = oldCents + oldTxCents
			case "income":
				restoredCents = oldCents - oldTxCents
			default:
				restoredCents = oldCents
			}

			var newCents int64
			switch editData.Type {
			case "expense":
				if restoredCents < newTxCents {
					return errors.New("insufficient wallet balance for approved edit")
				}
				newCents = restoredCents - newTxCents
			case "income":
				newCents = restoredCents + newTxCents
			}

			if err := s.repo.UpdateWalletBalance(ctx, tx, wallet.ID, money.FromCents(newCents)); err != nil {
				return errors.New("failed to update wallet balance")
			}
			if err := s.repo.UpdateTransactionRecord(ctx, tx, targetTx.ID, editData.Type, money.FromCents(newTxCents), &editData.Description); err != nil {
				return errors.New("failed to update transaction record")
			}
			s.maybeEnqueueLowBalance(ctx, tx, wallet, oldCents, newCents)
			balanceMutated = true

		default: // "add_transaction"
			wallet, err := s.repo.GetWalletForUpdate(ctx, tx, proposal.WalletID)
			if err != nil || wallet == nil {
				return errors.New("wallet not found")
			}
			familyID = wallet.FamilyID

			oldCents := money.ToCents(wallet.CurrentBalance)
			propCents := money.ToCents(proposal.Amount)
			if oldCents < propCents {
				return errors.New("insufficient wallet balance")
			}
			newCents := oldCents - propCents
			if err := s.repo.UpdateWalletBalance(ctx, tx, wallet.ID, money.FromCents(newCents)); err != nil {
				return errors.New("failed to update wallet balance")
			}

			record := &Transaction{
				ID:          uuid.NewString(),
				WalletID:    proposal.WalletID,
				FamilyID:    wallet.FamilyID,
				CreatedBy:   proposal.ProposedBy,
				Type:        "expense",
				Amount:      money.FromCents(propCents),
				Description: &proposal.Description,
			}
			if err := s.repo.CreateTransaction(ctx, tx, record); err != nil {
				return errors.New("failed to record expense transaction")
			}
			s.maybeEnqueueLowBalance(ctx, tx, wallet, oldCents, newCents)
			balanceMutated = true
		}

		if err := s.repo.UpdateProposalStatus(ctx, tx, proposalID, "approved", reviewerID); err != nil {
			return errors.New("failed to update proposal status")
		}

		if s.outboxRepo != nil && familyID != "" {
			title := ""
			if proposal.Title != nil {
				title = *proposal.Title
			}
			proposedBy := ""
			if proposal.ProposedBy != nil {
				proposedBy = *proposal.ProposedBy
			}
			evPayload := events.ProposalEventPayload{
				ProposalID:  proposalID,
				Title:       title,
				RequestType: proposal.RequestType,
				Amount:      proposal.Amount,
				Description: proposal.Description,
				ProposedBy:  proposedBy,
				ReviewerID:  reviewerID,
			}
			if err := s.outboxRepo.EnqueueTx(ctx, tx, events.EventProposalApproved, familyID, evPayload); err != nil {
				slog.Warn("Failed to enqueue proposal.approved outbox event", slog.Any("error", err))
			}
		}
		return nil
	})
	if err != nil {
		return err
	}

	if balanceMutated {
		s.invalidateWallets(ctx, familyID)
	}
	s.notifyOutbox()
	slog.Info("Proposal approved atomically", slog.String("proposal_id", proposalID), slog.String("reviewer_id", reviewerID))
	return nil
}

func (s *transactionService) RejectProposal(ctx context.Context, proposalID string, reviewerID string) error {
	err := s.db.WithUserContext(ctx, func(tx *sqlx.Tx) error {
		proposal, err := s.repo.GetProposalForUpdate(ctx, tx, proposalID)
		if err != nil || proposal == nil {
			return errors.New("proposal not found")
		}
		if proposal.Status != "pending" {
			return fmt.Errorf("proposal already processed with status: %s", proposal.Status)
		}

		wallet, err := s.repo.GetWalletForUpdate(ctx, tx, proposal.WalletID)
		if err != nil || wallet == nil {
			return errors.New("wallet not found")
		}

		if err := s.repo.UpdateProposalStatus(ctx, tx, proposalID, "rejected", reviewerID); err != nil {
			return errors.New("failed to reject proposal")
		}

		if s.outboxRepo != nil {
			title := ""
			if proposal.Title != nil {
				title = *proposal.Title
			}
			proposedBy := ""
			if proposal.ProposedBy != nil {
				proposedBy = *proposal.ProposedBy
			}
			evPayload := events.ProposalEventPayload{
				ProposalID:  proposalID,
				Title:       title,
				RequestType: proposal.RequestType,
				Amount:      proposal.Amount,
				Description: proposal.Description,
				ProposedBy:  proposedBy,
				ReviewerID:  reviewerID,
			}
			if err := s.outboxRepo.EnqueueTx(ctx, tx, events.EventProposalRejected, wallet.FamilyID, evPayload); err != nil {
				slog.Warn("Failed to enqueue proposal.rejected outbox event", slog.Any("error", err))
			}
		}
		return nil
	})
	if err != nil {
		return err
	}

	s.notifyOutbox()
	return nil
}
