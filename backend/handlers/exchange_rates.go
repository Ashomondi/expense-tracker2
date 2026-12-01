package handlers

import (
	"encoding/json"
	"net/http"
	"time"

	"backend/services"
	"backend/utils"

	"gorm.io/gorm"
)

type ExchangeRateHandler struct {
	DB      *gorm.DB
	JWTKey  []byte
	RateSvc services.ExchangeRateService
}

func NewExchangeRateHandler(db *gorm.DB, jwtKey []byte, rateSvc services.ExchangeRateService) *ExchangeRateHandler {
	return &ExchangeRateHandler{
		DB:      db,
		JWTKey:  jwtKey,
		RateSvc: rateSvc,
	}
}

// GetRates returns the latest exchange-rate snapshot used by the application.
func (h *ExchangeRateHandler) GetRates(w http.ResponseWriter, r *http.Request) {
	if _, err := utils.GetUserFromCookie(r, h.DB, h.JWTKey); err != nil {
		w.WriteHeader(http.StatusUnauthorized)
		json.NewEncoder(w).Encode(map[string]string{"error": "Unauthorized"})
		return
	}

	snapshot, err := h.RateSvc.Snapshot(r.Context())
	if err != nil {
		w.WriteHeader(http.StatusServiceUnavailable)
		json.NewEncoder(w).Encode(map[string]string{"error": "Exchange rates unavailable"})
		return
	}

	rates := make(map[string]float64, len(services.SupportedCurrencies))
	for _, code := range services.SupportedCurrencies {
		rates[code] = snapshot.Rates[code]
	}

	updatedAt := ""
	if !snapshot.UpdatedAt.IsZero() {
		updatedAt = snapshot.UpdatedAt.Format(time.RFC3339)
	}

	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"base":       snapshot.Base,
		"rates":      rates,
		"supported":  services.SupportedCurrencies,
		"updated_at": updatedAt,
		"stale":      snapshot.Stale,
		"available":  snapshot.Available,
		"source":     snapshot.Source,
	})
}
