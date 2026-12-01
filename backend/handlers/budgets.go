package handlers

import (
	"encoding/json"
	"net/http"
	"strings"

	"backend/models"
	"backend/services"
	"backend/utils"
	"gorm.io/gorm"
)

type BudgetHandler struct {
	DB     *gorm.DB
	JWTKey []byte
}

func NewBudgetHandler(db *gorm.DB, jwtKey []byte) *BudgetHandler {
	return &BudgetHandler{DB: db, JWTKey: jwtKey}
}

func (h *BudgetHandler) GetBudgets(w http.ResponseWriter, r *http.Request) {
	user, err := utils.GetUserFromCookie(r, h.DB, h.JWTKey)
	if err != nil {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}

	var budgets []models.Budget
	h.DB.Where("user_id = ?", user.ID).Find(&budgets)

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(budgets)
}

func (h *BudgetHandler) SetBudget(w http.ResponseWriter, r *http.Request) {
	user, err := utils.GetUserFromCookie(r, h.DB, h.JWTKey)
	if err != nil {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}

	var req struct {
		Category string  `json:"category"`
		Amount   float64 `json:"amount"`
		Currency string  `json:"currency"`
	}

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid request", http.StatusBadRequest)
		return
	}

	currency := services.NormalizeCurrency(req.Currency)
	if currency == "" {
		currency = services.CurrencyKES
	}
	if !services.IsSupportedCurrency(currency) {
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(map[string]string{"error": "Unsupported currency"})
		return
	}

	var budget models.Budget
	result := h.DB.Where("user_id = ? AND category = ?", user.ID, strings.TrimSpace(req.Category)).First(&budget)

	if result.Error != nil {
		budget = models.Budget{
			UserID:   user.ID,
			Category: strings.TrimSpace(req.Category),
			Amount:   req.Amount,
			Currency: currency,
		}
		h.DB.Create(&budget)
	} else {
		budget.Amount = req.Amount
		budget.Currency = currency
		h.DB.Save(&budget)
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(budget)
}
