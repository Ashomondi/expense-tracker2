package main

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"os"
	"time"

	"backend/handlers"
	"backend/models"
	"backend/repository"
	"backend/services"

	"gorm.io/driver/postgres"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

// Simple CORS & Security Middleware
func enableCORS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Adjust Origin URL in production
		frontendURL := os.Getenv("FRONTEND_URL")
		if frontendURL == "" {
			frontendURL = "http://localhost:5173"
		}
		w.Header().Set("Access-Control-Allow-Origin", frontendURL)
		w.Header().Set("Access-Control-Allow-Credentials", "true")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")

		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusOK)
			return
		}

		next.ServeHTTP(w, r)
	})
}

func main() {
	// 1. Initialize JWT Secret Key
	jwtSecret := os.Getenv("JWT_SECRET")
	if jwtSecret == "" {
		jwtSecret = "super-secret-spendly-key-change-in-production"
	}
	jwtKey := []byte(jwtSecret)

	// 2. Initialize Database (SQLite for development / change to Postgres for prod)
	var db *gorm.DB
	var err error
	dbURL := os.Getenv("DATABASE_URL")
	if dbURL != "" {
		log.Println("Connecting to PostgreSQL database...")
		db, err = gorm.Open(postgres.Open(dbURL), &gorm.Config{})
	} else {
		log.Println("Connecting to SQLite database...")
		db, err = gorm.Open(sqlite.Open("spendly.db"), &gorm.Config{})
	}

	if err != nil {
		log.Fatalf("Failed to connect to database: %v", err)
	}

	// 3. Auto-migrate DB Schema
	log.Println("Running database migrations...")
	if err := db.AutoMigrate(&models.User{}, &models.Expense{}, &models.Budget{}, &models.MpesaImport{}, &models.ExchangeRateSnapshot{}); err != nil {
		log.Fatalf("Failed to run migrations: %v", err)
	}

	// 4. Instantiate Repositories
	expenseRepo := repository.NewExpenseRepository(db)
	mpesaRepo := repository.NewMpesaRepository(db)
	exchangeRateRepo := repository.NewExchangeRateRepository(db)

	// 5. Instantiate Services
	exchangeRateSvc := services.NewExchangeRateService(exchangeRateRepo, services.ExchangeRateConfig{
		APIKey:   os.Getenv("EXCHANGERATE_API_KEY"),
		BaseURL:  os.Getenv("EXCHANGERATE_BASE_URL"),
		CacheTTL: envDuration("EXCHANGERATE_CACHE_TTL", 30*time.Minute),
	})
	exchangeRateSvc.Start(context.Background())

	expenseSvc := services.NewExpenseService(expenseRepo, exchangeRateSvc)
	mpesaSvc := services.NewMpesaService(mpesaRepo, expenseRepo)

	// 6. Instantiate Handlers
	authHandler := handlers.NewAuthHandler(db, jwtKey)
	expenseHandler := handlers.NewExpenseHandler(db, jwtKey, expenseSvc, exchangeRateSvc)
	budgetHandler := handlers.NewBudgetHandler(db, jwtKey)
	mpesaHandler := handlers.NewMpesaHandler(db, jwtKey, mpesaSvc, expenseSvc)
	exchangeRateHandler := handlers.NewExchangeRateHandler(db, jwtKey, exchangeRateSvc)

	// 5. Setup Router
	mux := http.NewServeMux()
	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"status":"ok","app":"Spendly API"}`))
	})

	// Authentication Endpoints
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
		case http.MethodDelete:
			expenseHandler.DeleteExpense(w, r)
		default:
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		}
	})

	// Monthly Summary Endpoint
	mux.HandleFunc("/api/expenses/summary", func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			expenseHandler.GetMonthlySummary(w, r)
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

	// M-Pesa Integration Endpoints
	mux.HandleFunc("/api/integrations/mpesa/import", func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodPost:
			mpesaHandler.ImportTransactions(w, r)
		case http.MethodDelete:
			mpesaHandler.DeleteImport(w, r)
		default:
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		}
	})

	mux.HandleFunc("/api/integrations/mpesa/preview", func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodPost:
			mpesaHandler.PreviewTransaction(w, r)
		default:
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		}
	})

	mux.HandleFunc("/api/integrations/mpesa/imports", func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			mpesaHandler.GetImportHistory(w, r)
		default:
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		}
	})

	mux.HandleFunc("/api/integrations/mpesa/status", func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			mpesaHandler.GetImportStatus(w, r)
		default:
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		}
	})

	mux.HandleFunc("/api/integrations/mpesa/expense", func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodPost:
			mpesaHandler.CreateExpenseFromImport(w, r)
		default:
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		}
	})

	// 7. Start Server
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	fmt.Printf("🚀 Spendly server running on http://localhost:%s\n", port)
	if err := http.ListenAndServe(":"+port, enableCORS(mux)); err != nil {
		log.Fatalf("Server failed: %v", err)
	}
}

func envDuration(key string, fallback time.Duration) time.Duration {
	value := os.Getenv(key)
	if value == "" {
		return fallback
	}
	parsed, err := time.ParseDuration(value)
	if err != nil || parsed <= 0 {
		log.Printf("invalid %s value %q, using %s", key, value, fallback)
		return fallback
	}
	return parsed
}
