package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"market-system/internal/domain"
	"market-system/internal/service"
)

type Handler struct {
	service *service.MarketService
}

func NewHandler(service *service.MarketService, adminAuth AdminAuthConfig) http.Handler {
	h := &Handler{service: service}
	mux := http.NewServeMux()

	mux.HandleFunc("/healthz", h.handleHealth)
	mux.HandleFunc("/v1/market/items", h.handleItems)
	mux.HandleFunc("/v1/market/items/", h.handleItemByID)
	mux.HandleFunc("/v1/market/buy", h.handleBuy)
	mux.HandleFunc("/v1/market/sell", h.handleSell)
	mux.HandleFunc("/v1/game/players/", h.handleGamePlayers)
	mux.HandleFunc("/admin", h.handleAdminPage)

	adminMux := http.NewServeMux()
	adminMux.HandleFunc("/v1/admin/items", h.handleAdminItems)
	adminMux.HandleFunc("/v1/admin/items/", h.handleAdminItemByID)

	mux.Handle("/v1/admin/items", adminAuthMiddleware(adminAuth, adminMux))
	mux.Handle("/v1/admin/items/", adminAuthMiddleware(adminAuth, adminMux))

	return mux
}

func (h *Handler) handleHealth(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeMethodNotAllowed(w)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (h *Handler) handleAdminPage(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeMethodNotAllowed(w)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write([]byte(adminPageHTML))
}

func (h *Handler) handleItems(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeMethodNotAllowed(w)
		return
	}

	items, err := h.service.ListItems(r.Context())
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) handleItemByID(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeMethodNotAllowed(w)
		return
	}

	itemID := strings.TrimPrefix(r.URL.Path, "/v1/market/items/")
	if itemID == "" || strings.Contains(itemID, "/") {
		writeJSON(w, http.StatusNotFound, errorResponse{Error: "not found"})
		return
	}

	item, err := h.service.GetItem(r.Context(), itemID)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, item)
}

func (h *Handler) handleBuy(w http.ResponseWriter, r *http.Request) {
	h.handleTrade(w, r, h.service.Buy)
}

func (h *Handler) handleSell(w http.ResponseWriter, r *http.Request) {
	h.handleTrade(w, r, h.service.Sell)
}

func (h *Handler) handleAdminItems(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		items, err := h.service.ListAdminItems(r.Context())
		if err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"items": items})
	case http.MethodPost:
		var req domain.AdminCreateItemRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, errorResponse{Error: "invalid JSON body"})
			return
		}

		item, err := h.service.CreateItem(r.Context(), req)
		if err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, item)
	default:
		writeMethodNotAllowed(w)
	}
}

func (h *Handler) handleAdminItemByID(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimPrefix(r.URL.Path, "/v1/admin/items/")
	parts := strings.Split(path, "/")
	if len(parts) != 2 || parts[0] == "" {
		writeJSON(w, http.StatusNotFound, errorResponse{Error: "not found"})
		return
	}

	itemID := parts[0]
	resource := parts[1]

	switch {
	case resource == "base-price" && r.Method == http.MethodPatch:
		h.handleAdminUpdateBasePrice(w, r, itemID)
	case resource == "restock" && r.Method == http.MethodPost:
		h.handleAdminRestock(w, r, itemID)
	case resource == "market-enabled" && r.Method == http.MethodPatch:
		h.handleAdminSetMarketEnabled(w, r, itemID)
	case resource == "listed" && r.Method == http.MethodPatch:
		h.handleAdminSetListed(w, r, itemID)
	default:
		if resource == "base-price" || resource == "restock" || resource == "market-enabled" || resource == "listed" {
			writeMethodNotAllowed(w)
			return
		}
		writeJSON(w, http.StatusNotFound, errorResponse{Error: "not found"})
	}
}

func (h *Handler) handleAdminUpdateBasePrice(w http.ResponseWriter, r *http.Request, itemID string) {
	var req domain.AdminUpdateBasePriceRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, errorResponse{Error: "invalid JSON body"})
		return
	}

	item, err := h.service.UpdateBasePrice(r.Context(), itemID, req)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, item)
}

func (h *Handler) handleAdminRestock(w http.ResponseWriter, r *http.Request, itemID string) {
	var req domain.AdminRestockRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, errorResponse{Error: "invalid JSON body"})
		return
	}

	item, err := h.service.RestockItem(r.Context(), itemID, req)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, item)
}

func (h *Handler) handleAdminSetMarketEnabled(w http.ResponseWriter, r *http.Request, itemID string) {
	var req domain.AdminSetMarketEnabledRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, errorResponse{Error: "invalid JSON body"})
		return
	}

	item, err := h.service.SetMarketEnabled(r.Context(), itemID, req)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, item)
}

func (h *Handler) handleAdminSetListed(w http.ResponseWriter, r *http.Request, itemID string) {
	var req domain.AdminSetListedRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, errorResponse{Error: "invalid JSON body"})
		return
	}

	item, err := h.service.SetListed(r.Context(), itemID, req)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, item)
}

func (h *Handler) handleTrade(w http.ResponseWriter, r *http.Request, fn func(context.Context, domain.TradeRequest) (domain.TradeResult, error)) {
	if r.Method != http.MethodPost {
		writeMethodNotAllowed(w)
		return
	}

	var req domain.TradeRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, errorResponse{Error: "invalid JSON body"})
		return
	}

	result, err := fn(r.Context(), req)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (h *Handler) handleGamePlayers(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimPrefix(r.URL.Path, "/v1/game/players/")
	parts := strings.Split(path, "/")
	if len(parts) < 2 || parts[0] == "" {
		writeJSON(w, http.StatusNotFound, errorResponse{Error: "not found"})
		return
	}

	playerID := parts[0]

	switch {
	case len(parts) == 2 && parts[1] == "wallet" && r.Method == http.MethodGet:
		wallet, err := h.service.GetPlayerWallet(r.Context(), playerID)
		if err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, wallet)
	case len(parts) == 3 && parts[1] == "wallet" && parts[2] == "credit" && r.Method == http.MethodPost:
		var req domain.AdjustWalletRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, errorResponse{Error: "invalid JSON body"})
			return
		}
		wallet, err := h.service.CreditPlayerWallet(r.Context(), playerID, req)
		if err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, wallet)
	case len(parts) == 3 && parts[1] == "inventory" && r.Method == http.MethodGet:
		item, err := h.service.GetPlayerInventoryItem(r.Context(), playerID, parts[2])
		if err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, item)
	case len(parts) == 3 && parts[1] == "inventory" && r.Method == http.MethodPost:
		var req domain.GrantInventoryRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, errorResponse{Error: "invalid JSON body"})
			return
		}
		item, err := h.service.GrantPlayerInventoryItem(r.Context(), playerID, req)
		if err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, item)
	default:
		writeJSON(w, http.StatusNotFound, errorResponse{Error: "not found"})
	}
}

type errorResponse struct {
	Error string `json:"error"`
}

func writeMethodNotAllowed(w http.ResponseWriter) {
	writeJSON(w, http.StatusMethodNotAllowed, errorResponse{Error: "method not allowed"})
}

func writeError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, domain.ErrInvalidRequestID),
		errors.Is(err, domain.ErrInvalidPlayerID),
		errors.Is(err, domain.ErrInvalidItemID),
		errors.Is(err, domain.ErrInvalidItemName),
		errors.Is(err, domain.ErrInvalidBasePrice),
		errors.Is(err, domain.ErrInvalidMinPrice),
		errors.Is(err, domain.ErrInvalidMaxPrice),
		errors.Is(err, domain.ErrInvalidThreshold),
		errors.Is(err, domain.ErrInvalidSensitivity),
		errors.Is(err, domain.ErrInvalidInitialStock),
		errors.Is(err, domain.ErrInvalidRestockAmount),
		errors.Is(err, domain.ErrInvalidQuantity),
		errors.Is(err, domain.ErrPricingConfiguration):
		writeJSON(w, http.StatusBadRequest, errorResponse{Error: err.Error()})
	case errors.Is(err, domain.ErrItemNotFound):
		writeJSON(w, http.StatusNotFound, errorResponse{Error: err.Error()})
	case errors.Is(err, domain.ErrItemAlreadyExists):
		writeJSON(w, http.StatusConflict, errorResponse{Error: err.Error()})
	case errors.Is(err, domain.ErrMarketDisabled),
		errors.Is(err, domain.ErrInsufficientStock),
		errors.Is(err, domain.ErrInsufficientFunds),
		errors.Is(err, domain.ErrInsufficientInventory),
		errors.Is(err, domain.ErrIdempotencyConflict):
		writeJSON(w, http.StatusConflict, errorResponse{Error: err.Error()})
	default:
		writeJSON(w, http.StatusInternalServerError, errorResponse{Error: "internal server error"})
	}
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}
