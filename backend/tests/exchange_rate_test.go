package tests

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"backend/models"
	"backend/repository"
	"backend/services"
)

type fakeRateServer struct {
	mu    sync.Mutex
	calls int
	fail  bool
	rates map[string]float64
	auth  string
}

func newFakeRateServer(rates map[string]float64) *fakeRateServer {
	return &fakeRateServer{rates: rates}
}

func (f *fakeRateServer) handler(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	f.calls++
	f.auth = r.Header.Get("Authorization")
	fail := f.fail
	rates := f.rates
	f.mu.Unlock()

	if fail {
		w.WriteHeader(http.StatusServiceUnavailable)
		_, _ = w.Write([]byte(`{"result":"error","code":"service_unavailable"}`))
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"result": "success",
		"base":   "USD",
		"rates":  rates,
	})
}

func (f *fakeRateServer) setFail(fail bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.fail = fail
}

func (f *fakeRateServer) callCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.calls
}

func TestConvertWithRates(t *testing.T) {
	rates := map[string]float64{
		"USD": 1,
		"KES": 130,
		"EUR": 0.92,
		"GBP": 0.77,
	}

	tests := []struct {
		name   string
		amount float64
		from   string
		to     string
		want   float64
	}{
		{name: "identity", amount: 125.75, from: "KES", to: "KES", want: 125.75},
		{name: "kes to usd", amount: 130, from: "KES", to: "USD", want: 1},
		{name: "usd to kes", amount: 1, from: "USD", to: "KES", want: 130},
		{name: "usd to eur", amount: 100, from: "USD", to: "EUR", want: 92},
		{name: "eur to gbp", amount: 92, from: "EUR", to: "GBP", want: 77},
		{name: "lowercase currency", amount: 130, from: "kes", to: "usd", want: 1},
		{name: "rounds to cents", amount: 1, from: "KES", to: "USD", want: 0.01},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := services.ConvertWithRates(tt.amount, tt.from, tt.to, rates)
			if err != nil {
				t.Fatalf("ConvertWithRates failed: %v", err)
			}
			if got != tt.want {
				t.Errorf("expected %.2f, got %.2f", tt.want, got)
			}
		})
	}
}

func TestConvertWithRatesRejectsUnsupportedCurrency(t *testing.T) {
	rates := map[string]float64{"USD": 1, "KES": 130, "EUR": 0.92, "GBP": 0.77}

	if _, err := services.ConvertWithRates(10, "JPY", "USD", rates); err != services.ErrUnsupportedCurrency {
		t.Fatalf("expected ErrUnsupportedCurrency, got %v", err)
	}
	if _, err := services.ConvertWithRates(10, "USD", "JPY", rates); err != services.ErrUnsupportedCurrency {
		t.Fatalf("expected ErrUnsupportedCurrency, got %v", err)
	}
}

func TestExchangeRateServiceRefreshesAndCaches(t *testing.T) {
	fake := newFakeRateServer(map[string]float64{"KES": 130.142, "EUR": 0.91801, "GBP": 0.76604})
	server := httptest.NewServer(http.HandlerFunc(fake.handler))
	defer server.Close()

	svc := services.NewExchangeRateService(nil, services.ExchangeRateConfig{
		APIKey:   "test-key",
		BaseURL:  server.URL,
		CacheTTL: time.Hour,
	})

	first, err := svc.Snapshot(context.Background())
	if err != nil {
		t.Fatalf("Snapshot failed: %v", err)
	}
	if !first.Available || first.Stale {
		t.Fatalf("expected fresh available rates, got %+v", first)
	}
	if first.Rates["KES"] != 130.142 || first.Rates["USD"] != 1 {
		t.Errorf("unexpected rates: %+v", first.Rates)
	}
	if first.UpdatedAt.IsZero() {
		t.Error("expected updated_at to be set")
	}
	if fake.auth != "Bearer test-key" {
		t.Errorf("expected bearer auth header, got %q", fake.auth)
	}

	second, err := svc.Snapshot(context.Background())
	if err != nil {
		t.Fatalf("second Snapshot failed: %v", err)
	}
	if fake.callCount() != 1 {
		t.Errorf("expected one upstream call while cache is fresh, got %d", fake.callCount())
	}
	if second.Rates["KES"] != first.Rates["KES"] {
		t.Errorf("expected cached rates to be reused")
	}
}

func TestExchangeRateServiceRefreshesAfterTTL(t *testing.T) {
	fake := newFakeRateServer(map[string]float64{"KES": 130, "EUR": 0.92, "GBP": 0.77})
	server := httptest.NewServer(http.HandlerFunc(fake.handler))
	defer server.Close()

	svc := services.NewExchangeRateService(nil, services.ExchangeRateConfig{
		APIKey:   "test-key",
		BaseURL:  server.URL,
		CacheTTL: 20 * time.Millisecond,
	})

	if _, err := svc.Snapshot(context.Background()); err != nil {
		t.Fatalf("Snapshot failed: %v", err)
	}
	time.Sleep(30 * time.Millisecond)
	if _, err := svc.Snapshot(context.Background()); err != nil {
		t.Fatalf("second Snapshot failed: %v", err)
	}

	if fake.callCount() != 2 {
		t.Errorf("expected refresh after TTL, got %d upstream calls", fake.callCount())
	}
}

func TestExchangeRateServiceFallsBackToCache(t *testing.T) {
	db := SetupTestDB(t)
	repo := repository.NewExchangeRateRepository(db)
	fake := newFakeRateServer(map[string]float64{"KES": 130, "EUR": 0.92, "GBP": 0.77})
	server := httptest.NewServer(http.HandlerFunc(fake.handler))
	defer server.Close()

	cfg := services.ExchangeRateConfig{
		APIKey:   "test-key",
		BaseURL:  server.URL,
		CacheTTL: 20 * time.Millisecond,
	}
	svc := services.NewExchangeRateService(repo, cfg)
	if _, err := svc.Snapshot(context.Background()); err != nil {
		t.Fatalf("initial Snapshot failed: %v", err)
	}

	time.Sleep(30 * time.Millisecond)
	fake.setFail(true)
	stale, err := svc.Snapshot(context.Background())
	if err != nil {
		t.Fatalf("Snapshot should not fail when cache exists: %v", err)
	}
	if !stale.Stale {
		t.Error("expected stale rates after upstream failure")
	}
	if !stale.Available {
		t.Error("expected cached rates to remain available")
	}
	if stale.Rates["KES"] != 130 {
		t.Errorf("expected cached KES rate, got %v", stale.Rates["KES"])
	}

	freshService := services.NewExchangeRateService(repo, cfg)
	loaded, err := freshService.Snapshot(context.Background())
	if err != nil {
		t.Fatalf("reloaded Snapshot failed: %v", err)
	}
	if !loaded.Available || loaded.Rates["KES"] != 130 {
		t.Errorf("expected persisted rates to load after restart, got %+v", loaded)
	}
}

func TestExchangeRateServiceFallsBackWithoutCache(t *testing.T) {
	svc := services.NewExchangeRateService(nil, services.ExchangeRateConfig{
		APIKey:   "test-key",
		BaseURL:  "http://127.0.0.1:1",
		CacheTTL: 20 * time.Millisecond,
	})

	snapshot, err := svc.Snapshot(context.Background())
	if err != nil {
		t.Fatalf("Snapshot should not fail without cache: %v", err)
	}
	if snapshot.Available {
		t.Error("expected fallback rates to be marked unavailable")
	}
	if !snapshot.Stale {
		t.Error("expected fallback rates to be marked stale")
	}
	if snapshot.Rates["KES"] <= 0 {
		t.Error("expected fallback rates to allow conversion")
	}
}

func TestExchangeRateServiceWithoutAPIKey(t *testing.T) {
	svc := services.NewExchangeRateService(nil, services.ExchangeRateConfig{})
	snapshot, err := svc.Snapshot(context.Background())
	if err != nil {
		t.Fatalf("Snapshot should not fail without an API key: %v", err)
	}
	if snapshot.Available || !snapshot.Stale {
		t.Errorf("expected unavailable stale fallback, got %+v", snapshot)
	}
}

func TestExchangeRateServiceRejectsIncompleteRates(t *testing.T) {
	fake := newFakeRateServer(map[string]float64{"KES": 130, "EUR": 0.92})
	server := httptest.NewServer(http.HandlerFunc(fake.handler))
	defer server.Close()

	svc := services.NewExchangeRateService(nil, services.ExchangeRateConfig{
		APIKey:  "test-key",
		BaseURL: server.URL,
	})

	if err := svc.Refresh(context.Background()); err == nil {
		t.Fatal("expected refresh to fail when GBP is missing")
	}
}

func TestMonthlySummaryConvertsMixedCurrencies(t *testing.T) {
	db := SetupTestDB(t)
	user := CreateUniqueTestUser(t, db)
	fake := newFakeRateServer(map[string]float64{"KES": 100, "EUR": 0.5, "GBP": 0.8})
	server := httptest.NewServer(http.HandlerFunc(fake.handler))
	defer server.Close()

	rateSvc := services.NewExchangeRateService(repository.NewExchangeRateRepository(db), services.ExchangeRateConfig{
		APIKey:  "test-key",
		BaseURL: server.URL,
	})
	expenseRepo := repository.NewExpenseRepository(db)
	expenseSvc := services.NewExpenseService(expenseRepo, rateSvc)

	now := time.Now()
	expenses := []*models.Expense{
		{UserID: user.ID, Title: "KES expense", Amount: 1000, Category: "Food & Drink", Currency: "KES", Date: now},
		{UserID: user.ID, Title: "USD expense", Amount: 10, Category: "Transport", Currency: "USD", Date: now},
	}
	for _, expense := range expenses {
		if err := expenseRepo.Create(expense); err != nil {
			t.Fatalf("Create failed: %v", err)
		}
	}

	summary, err := expenseSvc.GetMonthlySummary(user.ID, now.Year(), int(now.Month()), "USD")
	if err != nil {
		t.Fatalf("GetMonthlySummary failed: %v", err)
	}

	if summary.TotalAmount != 20 {
		t.Errorf("expected converted total 20 USD, got %.2f", summary.TotalAmount)
	}
	if summary.CategoryTotals["Food & Drink"] != 10 || summary.CategoryTotals["Transport"] != 10 {
		t.Errorf("unexpected category totals: %+v", summary.CategoryTotals)
	}
	if summary.Currency != "USD" {
		t.Errorf("expected USD currency, got %s", summary.Currency)
	}
	if summary.ExchangeRatesStale {
		t.Error("expected fresh rates")
	}
	if summary.ExchangeRateUpdatedAt == nil {
		t.Error("expected exchange rate timestamp")
	}

	stored, err := expenseRepo.FindByID(expenses[0].ID)
	if err != nil {
		t.Fatalf("FindByID failed: %v", err)
	}
	if stored.Amount != 1000 || stored.Currency != "KES" {
		t.Errorf("original expense was modified: amount=%v currency=%s", stored.Amount, stored.Currency)
	}
}

func TestMonthlySummaryRejectsUnsupportedCurrency(t *testing.T) {
	db := SetupTestDB(t)
	user := CreateUniqueTestUser(t, db)
	expenseSvc := services.NewExpenseService(repository.NewExpenseRepository(db))

	_, err := expenseSvc.GetMonthlySummary(user.ID, time.Now().Year(), int(time.Now().Month()), "JPY")
	if err != services.ErrUnsupportedCurrency {
		t.Fatalf("expected ErrUnsupportedCurrency, got %v", err)
	}
}

func TestExchangeRateSnapshotPersistsAndReloads(t *testing.T) {
	db := SetupTestDB(t)
	repo := repository.NewExchangeRateRepository(db)

	snapshot := &models.ExchangeRateSnapshot{
		Base:      "USD",
		RatesJSON: `{"USD":1,"KES":130,"EUR":0.92,"GBP":0.77}`,
		UpdatedAt: time.Now().UTC().Truncate(time.Second),
	}
	if err := repo.Save(snapshot); err != nil {
		t.Fatalf("Save failed: %v", err)
	}

	loaded, err := repo.LoadLatest()
	if err != nil {
		t.Fatalf("LoadLatest failed: %v", err)
	}
	if loaded == nil {
		t.Fatal("expected persisted snapshot")
	}
	if loaded.RatesJSON != snapshot.RatesJSON {
		t.Errorf("expected %s, got %s", snapshot.RatesJSON, loaded.RatesJSON)
	}
}
