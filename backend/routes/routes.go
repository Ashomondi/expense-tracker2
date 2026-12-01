package routes

import (
	"net/http"
	"os"

	"backend/handlers"
	"backend/middleware"
	"backend/repository"
	"backend/services"

	"gorm.io/gorm"
)

// RegisterRoutes sets up all API endpoints and applies global middleware
func RegisterRoutes(db *gorm.DB, jwtKey []byte) http.Handler {
	mux := http.NewServeMux()

	// Instantiate Services
	rateRepo := repository.NewExchangeRateRepository(db)
	rateSvc := services.NewExchangeRateService(rateRepo, services.ExchangeRateConfig{
		APIKey: os.Getenv("EXCHANGERATE_API_KEY"),
	})
	expenseSvc := services.NewExpenseService(repository.NewExpenseRepository(db), rateSvc)

	// Instantiate Handlers
	authHandler := handlers.NewAuthHandler(db, jwtKey)
	expenseHandler := handlers.NewExpenseHandler(db, jwtKey, expenseSvc, rateSvc)
	budgetHandler := handlers.NewBudgetHandler(db, jwtKey)
	exchangeRateHandler := handlers.NewExchangeRateHandler(db, jwtKey, rateSvc)

	// Health Check Endpoint
	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(`{"status":"ok","app":"Spendly API"}`))
	})

	// Auth Endpoints
	mux.HandleFunc("/api/signup", authHandler.SignUp)
	mux.HandleFunc("/api/login", authHandler.Login)
	mux.HandleFunc("/api/me", authHandler.GetMe)
	mux.HandleFunc("/api/logout", authHandler.Logout)

	// Exchange Rate Endpoint
	mux.HandleFunc("/api/exchange-rates", func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			exchangeRateHandler.GetRates(w, r)
		default:
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		}
	})

	// Expense Endpoints
	mux.HandleFunc("/api/expenses", func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			expenseHandler.GetExpenses(w, r)
		case http.MethodPost:
			expenseHandler.CreateExpense(w, r)
		default:
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		}
	})

	// Budget Endpoints
	mux.HandleFunc("/api/budgets", func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			budgetHandler.GetBudgets(w, r)
		case http.MethodPost, http.MethodPut:
			budgetHandler.SetBudget(w, r)
		default:
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		}
	})

	// Return standard mux wrapped with CORS middleware
	return middleware.EnableCORS(mux)
}
