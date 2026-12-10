package transaction

import (
	"net/http"
	"strconv"

	"github.com/Bainandhika/acis/backend/internal/infrastructure/database"
	"github.com/Bainandhika/acis/backend/internal/shared/httputil"
)

type TransactionHandler struct {
	svc TransactionService
}

func NewHandler(svc TransactionService) *TransactionHandler {
	return &TransactionHandler{svc: svc}
}

func (h *TransactionHandler) CreateTransaction(w http.ResponseWriter, r *http.Request) {
	info, _ := database.UserAuthFromContext(r.Context())
	familyID, _ := httputil.FamilyIDFromContext(r.Context())

	var req CreateTransactionDTO
	if err := httputil.DecodeJSON(r, &req); err != nil {
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := req.Validate(); err != nil {
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}

	req.UserID = info.UserID
	req.FamilyID = familyID
	res, err := h.svc.CreateDirectTransaction(r.Context(), req)
	if err != nil {
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}

	httputil.WriteJSON(w, http.StatusCreated, map[string]any{
		"message": "Transaction created successfully",
		"data":    res,
	})
}

func (h *TransactionHandler) UpdateTransaction(w http.ResponseWriter, r *http.Request) {
	info, _ := database.UserAuthFromContext(r.Context())
	familyID, _ := httputil.FamilyIDFromContext(r.Context())
	txID := r.PathValue("id")

	var req UpdateTransactionDTO
	if err := httputil.DecodeJSON(r, &req); err != nil {
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := req.Validate(); err != nil {
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}

	req.UserID = info.UserID
	req.FamilyID = familyID
	res, err := h.svc.UpdateTransaction(r.Context(), txID, req)
	if err != nil {
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}

	httputil.WriteJSON(w, http.StatusOK, map[string]any{
		"message": "Transaction updated successfully",
		"data":    res,
	})
}

func (h *TransactionHandler) GetTransactions(w http.ResponseWriter, r *http.Request) {
	familyID, _ := httputil.FamilyIDFromContext(r.Context())

	var year, month int
	if yStr := r.URL.Query().Get("year"); yStr != "" {
		year, _ = strconv.Atoi(yStr)
	}
	if mStr := r.URL.Query().Get("month"); mStr != "" {
		month, _ = strconv.Atoi(mStr)
	}

	res, err := h.svc.GetTransactions(r.Context(), familyID, year, month)
	if err != nil {
		httputil.WriteError(w, http.StatusInternalServerError, err.Error())
		return
	}

	httputil.WriteJSON(w, http.StatusOK, map[string]any{"data": res})
}

func (h *TransactionHandler) CreateProposal(w http.ResponseWriter, r *http.Request) {
	info, _ := database.UserAuthFromContext(r.Context())

	var req CreateProposalDTO
	if err := httputil.DecodeJSON(r, &req); err != nil {
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := req.Validate(); err != nil {
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}

	req.ProposedBy = info.UserID
	res, err := h.svc.CreateProposal(r.Context(), req)
	if err != nil {
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}

	httputil.WriteJSON(w, http.StatusCreated, map[string]any{
		"message": "Proposal created successfully",
		"data":    res,
	})
}

func (h *TransactionHandler) GetProposals(w http.ResponseWriter, r *http.Request) {
	familyID, _ := httputil.FamilyIDFromContext(r.Context())

	res, err := h.svc.GetProposals(r.Context(), familyID)
	if err != nil {
		httputil.WriteError(w, http.StatusInternalServerError, err.Error())
		return
	}

	httputil.WriteJSON(w, http.StatusOK, map[string]any{"data": res})
}

func (h *TransactionHandler) ApproveProposal(w http.ResponseWriter, r *http.Request) {
	info, _ := database.UserAuthFromContext(r.Context())
	proposalID := r.PathValue("id")

	if err := h.svc.ApproveProposal(r.Context(), proposalID, info.UserID); err != nil {
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}

	httputil.WriteJSON(w, http.StatusOK, map[string]string{"message": "Proposal approved successfully"})
}

func (h *TransactionHandler) RejectProposal(w http.ResponseWriter, r *http.Request) {
	info, _ := database.UserAuthFromContext(r.Context())
	proposalID := r.PathValue("id")

	if err := h.svc.RejectProposal(r.Context(), proposalID, info.UserID); err != nil {
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}

	httputil.WriteJSON(w, http.StatusOK, map[string]string{"message": "Proposal rejected successfully"})
}

func (h *TransactionHandler) DeleteTransaction(w http.ResponseWriter, r *http.Request) {
	familyID, _ := httputil.FamilyIDFromContext(r.Context())
	txID := r.PathValue("id")

	if err := h.svc.DeleteTransaction(r.Context(), txID, familyID); err != nil {
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}

	httputil.WriteJSON(w, http.StatusOK, map[string]string{"message": "Transaction deleted successfully"})
}
