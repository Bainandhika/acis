package family

import (
	"errors"
	"net/http"

	"github.com/Bainandhika/acis/backend/internal/infrastructure/database"
	"github.com/Bainandhika/acis/backend/internal/shared/httputil"
)

type FamilyHandler struct {
	svc FamilyService
}

func NewHandler(svc FamilyService) *FamilyHandler {
	return &FamilyHandler{svc: svc}
}

func (h *FamilyHandler) CreateFamily(w http.ResponseWriter, r *http.Request) {
	info, ok := database.UserAuthFromContext(r.Context())
	if !ok || info.UserID == "" {
		httputil.WriteError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	var req CreateFamilyReq
	if err := httputil.DecodeJSON(r, &req); err != nil {
		status := http.StatusBadRequest
		if errors.Is(err, httputil.ErrPayloadTooLarge) {
			status = http.StatusRequestEntityTooLarge
		}
		httputil.WriteError(w, status, err.Error())
		return
	}
	if err := req.Validate(); err != nil {
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}

	res, err := h.svc.CreateFamily(r.Context(), info.UserID, req.Name)
	if err != nil {
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}

	httputil.WriteJSON(w, http.StatusCreated, map[string]any{
		"message": "Family created successfully",
		"data":    res,
	})
}

func (h *FamilyHandler) JoinFamily(w http.ResponseWriter, r *http.Request) {
	info, ok := database.UserAuthFromContext(r.Context())
	if !ok || info.UserID == "" {
		httputil.WriteError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	var req JoinFamilyReq
	if err := httputil.DecodeJSON(r, &req); err != nil {
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := req.Validate(); err != nil {
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}

	res, err := h.svc.JoinFamily(r.Context(), info.UserID, req.InviteCode)
	if err != nil {
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}

	httputil.WriteJSON(w, http.StatusOK, map[string]any{
		"message": "Joined family successfully",
		"data":    res,
	})
}

func (h *FamilyHandler) GetMyFamily(w http.ResponseWriter, r *http.Request) {
	info, ok := database.UserAuthFromContext(r.Context())
	if !ok || info.UserID == "" {
		httputil.WriteError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	res, err := h.svc.GetMyFamily(r.Context(), info.UserID)
	if err != nil {
		httputil.WriteError(w, http.StatusInternalServerError, err.Error())
		return
	}
	httputil.WriteJSON(w, http.StatusOK, map[string]any{"data": res})
}

func (h *FamilyHandler) UpdateSettings(w http.ResponseWriter, r *http.Request) {
	familyID, _ := httputil.FamilyIDFromContext(r.Context())

	var req UpdateFamilySettingsReq
	if err := httputil.DecodeJSON(r, &req); err != nil && !errors.Is(err, httputil.ErrEmptyBody) {
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}

	if err := h.svc.UpdateFamilySettings(r.Context(), familyID, req); err != nil {
		httputil.WriteError(w, http.StatusInternalServerError, err.Error())
		return
	}

	httputil.WriteJSON(w, http.StatusOK, map[string]string{"message": "Family settings updated successfully"})
}

func (h *FamilyHandler) CreateWallet(w http.ResponseWriter, r *http.Request) {
	info, _ := database.UserAuthFromContext(r.Context())
	familyID, _ := httputil.FamilyIDFromContext(r.Context())

	var req CreateWalletReq
	if err := httputil.DecodeJSON(r, &req); err != nil {
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := req.Validate(); err != nil {
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}

	res, err := h.svc.CreateWallet(r.Context(), info.UserID, familyID, req)
	if err != nil {
		httputil.WriteError(w, http.StatusInternalServerError, err.Error())
		return
	}

	httputil.WriteJSON(w, http.StatusCreated, map[string]any{
		"message": "Wallet created successfully",
		"data":    res,
	})
}

func (h *FamilyHandler) UpdateFamily(w http.ResponseWriter, r *http.Request) {
	familyID, _ := httputil.FamilyIDFromContext(r.Context())

	var req UpdateFamilyReq
	if err := httputil.DecodeJSON(r, &req); err != nil {
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := req.Validate(); err != nil {
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}

	if err := h.svc.UpdateFamilyName(r.Context(), familyID, req.Name); err != nil {
		httputil.WriteError(w, http.StatusInternalServerError, err.Error())
		return
	}

	httputil.WriteJSON(w, http.StatusOK, map[string]string{"message": "Family name updated successfully"})
}

func (h *FamilyHandler) UpdateWallet(w http.ResponseWriter, r *http.Request) {
	familyID, _ := httputil.FamilyIDFromContext(r.Context())
	walletID := r.PathValue("id")

	var req UpdateWalletReq
	if err := httputil.DecodeJSON(r, &req); err != nil {
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := req.Validate(); err != nil {
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}

	res, err := h.svc.UpdateWallet(r.Context(), walletID, familyID, req)
	if err != nil {
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}

	httputil.WriteJSON(w, http.StatusOK, map[string]any{
		"message": "Wallet updated successfully",
		"data":    res,
	})
}

func (h *FamilyHandler) DeleteWallet(w http.ResponseWriter, r *http.Request) {
	familyID, _ := httputil.FamilyIDFromContext(r.Context())
	walletID := r.PathValue("id")

	if err := h.svc.DeleteWallet(r.Context(), walletID, familyID); err != nil {
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}

	httputil.WriteJSON(w, http.StatusOK, map[string]string{"message": "Wallet deleted successfully"})
}

func (h *FamilyHandler) GetWallets(w http.ResponseWriter, r *http.Request) {
	familyID, _ := httputil.FamilyIDFromContext(r.Context())

	res, err := h.svc.GetWallets(r.Context(), familyID)
	if err != nil {
		httputil.WriteError(w, http.StatusInternalServerError, err.Error())
		return
	}

	httputil.WriteJSON(w, http.StatusOK, map[string]any{"data": res})
}

func (h *FamilyHandler) RemoveMember(w http.ResponseWriter, r *http.Request) {
	info, ok := database.UserAuthFromContext(r.Context())
	if !ok || info.UserID == "" {
		httputil.WriteError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	familyID, _ := httputil.FamilyIDFromContext(r.Context())
	memberID := r.PathValue("id")

	if err := h.svc.RemoveMember(r.Context(), info.UserID, memberID, familyID); err != nil {
		httputil.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}

	httputil.WriteJSON(w, http.StatusOK, map[string]string{"message": "Member removed successfully"})
}
