package handlers

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"backend/models"
	"backend/services"
	"backend/utils"

	"gorm.io/gorm"
)

type ExpenseHandler struct {
	DB         *gorm.DB
	JWTKey     []byte
	ExpenseSvc services.ExpenseService
	RateSvc    services.ExchangeRateService
}

func NewExpenseHandler(db *gorm.DB, jwtKey []byte, expenseSvc services.ExpenseService, rateSvc services.ExchangeRateService) *ExpenseHandler {
	return &ExpenseHandler{
		DB:         db,
		JWTKey:     jwtKey,
		ExpenseSvc: expenseSvc,
		RateSvc:    rateSvc,
	}
}

// Get User's Expenses
func (h *ExpenseHandler) GetExpenses(w http.ResponseWriter, r *http.Request) {
	user, err := utils.GetUserFromCookie(r, h.DB, h.JWTKey)
	if err != nil {
		w.WriteHeader(http.StatusUnauthorized)
		json.NewEncoder(w).Encode(map[string]string{"error": "Unauthorized"})
		return
	}

	var expenses []models.Expense
	h.DB.Where("user_id = ?", user.ID).Order("date desc").Find(&expenses)

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(expenses)
}

// Create New Expense
func (h *ExpenseHandler) CreateExpense(w http.ResponseWriter, r *http.Request) {
	user, err := utils.GetUserFromCookie(r, h.DB, h.JWTKey)
	if err != nil {
		w.WriteHeader(http.StatusUnauthorized)
		json.NewEncoder(w).Encode(map[string]string{"error": "Unauthorized"})
		return
	}

	var input models.CreateExpenseInput
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(map[string]string{"error": "Invalid request payload"})
		return
	}

	// Validate required fields
	if strings.TrimSpace(input.Title) == "" {
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(map[string]string{"error": "Title is required"})
		return
	}

	if input.Amount <= 0 {
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(map[string]string{"error": "Amount must be greater than zero"})
		return
	}

	if strings.TrimSpace(input.Category) == "" {
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(map[string]string{"error": "Category is required"})
		return
	}

	parsedDate, err := time.Parse("2006-01-02", input.Date)
	if err != nil {
		parsedDate = time.Now()
	}

	currency := strings.TrimSpace(input.Currency)
	if currency == "" {
		currency = "KES"
	}

	expense := models.Expense{
		UserID:   user.ID,
		Title:    strings.TrimSpace(input.Title),
		Amount:   input.Amount,
		Category: strings.TrimSpace(input.Category),
		Currency: currency,
		Date:     parsedDate,
	}

	if err := h.DB.Create(&expense).Error; err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		json.NewEncoder(w).Encode(map[string]string{"error": "Failed to create expense"})
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(expense)
}

// Delete Expense
func (h *ExpenseHandler) DeleteExpense(w http.ResponseWriter, r *http.Request) {
	user, err := utils.GetUserFromCookie(r, h.DB, h.JWTKey)
	if err != nil {
		w.WriteHeader(http.StatusUnauthorized)
		json.NewEncoder(w).Encode(map[string]string{"error": "Unauthorized"})
		return
	}

	var input struct {
		ID uint `json:"id"`
	}

	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(map[string]string{"error": "Invalid request payload"})
		return
	}

	result := h.DB.Where("id = ? AND user_id = ?", input.ID, user.ID).Delete(&models.Expense{})
	if result.Error != nil {
		w.WriteHeader(http.StatusInternalServerError)
		json.NewEncoder(w).Encode(map[string]string{"error": "Failed to delete expense"})
		return
	}

	if result.RowsAffected == 0 {
		w.WriteHeader(http.StatusNotFound)
		json.NewEncoder(w).Encode(map[string]string{"error": "Expense not found"})
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{"message": "Expense deleted"})
}

// GetMonthlySummary godoc
// @Summary Get monthly summary of user's expenses
// @Description Get current month's totals converted to the requested display currency
// @Tags expenses
// @Accept json
// @Produce json
// @Param currency query string false "Display currency (KES, USD, EUR, GBP)"
// @Success 200 {object} models.MonthlySummaryResponse
// @Router /expenses/summary [get]
func (h *ExpenseHandler) GetMonthlySummary(w http.ResponseWriter, r *http.Request) {
	user, err := utils.GetUserFromCookie(r, h.DB, h.JWTKey)
	if err != nil {
		w.WriteHeader(http.StatusUnauthorized)
		json.NewEncoder(w).Encode(map[string]string{"error": "Unauthorized"})
		return
	}

	currency := services.NormalizeCurrency(r.URL.Query().Get("currency"))
	if currency == "" {
		currency = services.CurrencyKES
	}
	if !services.IsSupportedCurrency(currency) {
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(map[string]string{"error": "Unsupported currency"})
		return
	}

	now := time.Now()
	summary, err := h.ExpenseSvc.GetMonthlySummary(user.ID, now.Year(), int(now.Month()), currency)
	if err != nil {
		if errors.Is(err, services.ErrUnsupportedCurrency) {
			w.WriteHeader(http.StatusBadRequest)
			json.NewEncoder(w).Encode(map[string]string{"error": "Unsupported currency"})
			return
		}
		w.WriteHeader(http.StatusInternalServerError)
		json.NewEncoder(w).Encode(map[string]string{"error": "Failed to fetch monthly summary"})
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(summary)
}
