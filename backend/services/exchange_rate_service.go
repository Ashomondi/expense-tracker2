package services

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"math"
	"net/http"
	"strings"
	"sync"
	"time"

	"backend/models"
	"backend/repository"
)

const (
	CurrencyKES = "KES"
	CurrencyUSD = "USD"
	CurrencyEUR = "EUR"
	CurrencyGBP = "GBP"

	defaultExchangeRateBaseURL = "https://api.exchangerate.dev/v1"
	defaultExchangeRateTTL     = 30 * time.Minute
	exchangeRateHTTPTimeout    = 10 * time.Second
)

var (
	ErrUnsupportedCurrency = errors.New("unsupported currency")
	ErrRatesUnavailable    = errors.New("exchange rates unavailable")
)

// SupportedCurrencies is the single source of truth for currencies Spendly
// accepts for display, budget and conversion purposes.
var SupportedCurrencies = []string{CurrencyKES, CurrencyUSD, CurrencyEUR, CurrencyGBP}

// fallbackRates are last-resort indicative rates expressed as units per USD.
// They are only used when no live or cached snapshot exists.
var fallbackRates = map[string]float64{
	CurrencyUSD: 1,
	CurrencyKES: 130.0,
	CurrencyEUR: 0.92,
	CurrencyGBP: 0.77,
}

type RateSnapshot struct {
	Base      string
	Rates     map[string]float64
	UpdatedAt time.Time
	Stale     bool
	Available bool
	Source    string
}

type ExchangeRateConfig struct {
	APIKey     string
	BaseURL    string
	CacheTTL   time.Duration
	HTTPClient *http.Client
}

type ExchangeRateService interface {
	Snapshot(ctx context.Context) (*RateSnapshot, error)
	Convert(amount float64, from, to string) (float64, error)
	Refresh(ctx context.Context) error
	Start(ctx context.Context)
}

type exchangeRateService struct {
	repo    repository.ExchangeRateRepository
	apiKey  string
	baseURL string
	ttl     time.Duration
	client  *http.Client

	mu          sync.RWMutex
	snapshot    RateSnapshot
	lastAttempt time.Time
	refreshMu   sync.Mutex
}

func NewExchangeRateService(repo repository.ExchangeRateRepository, cfg ExchangeRateConfig) ExchangeRateService {
	baseURL := strings.TrimSpace(cfg.BaseURL)
	if baseURL == "" {
		baseURL = defaultExchangeRateBaseURL
	}
	ttl := cfg.CacheTTL
	if ttl <= 0 {
		ttl = defaultExchangeRateTTL
	}
	client := cfg.HTTPClient
	if client == nil {
		client = &http.Client{Timeout: exchangeRateHTTPTimeout}
	}

	svc := &exchangeRateService{
		repo:    repo,
		apiKey:  strings.TrimSpace(cfg.APIKey),
		baseURL: strings.TrimRight(baseURL, "/"),
		ttl:     ttl,
		client:  client,
		snapshot: RateSnapshot{
			Base:      CurrencyUSD,
			Rates:     cloneRates(fallbackRates),
			Stale:     true,
			Available: false,
			Source:    "fallback",
		},
	}

	svc.loadPersistedSnapshot()
	return svc
}

func (s *exchangeRateService) loadPersistedSnapshot() {
	if s.repo == nil {
		return
	}

	stored, err := s.repo.LoadLatest()
	if err != nil {
		log.Printf("exchange rates: could not load cached snapshot: %v", err)
		return
	}
	if stored == nil {
		return
	}

	rates := map[string]float64{}
	if err := json.Unmarshal([]byte(stored.RatesJSON), &rates); err != nil {
		log.Printf("exchange rates: cached snapshot is invalid: %v", err)
		return
	}
	if !hasSupportedRates(rates) {
		log.Println("exchange rates: cached snapshot is missing supported currencies")
		return
	}

	rates[CurrencyUSD] = 1
	s.snapshot = RateSnapshot{
		Base:      CurrencyUSD,
		Rates:     rates,
		UpdatedAt: stored.UpdatedAt,
		Stale:     false,
		Available: true,
		Source:    "cache",
	}
}

// Snapshot returns the current rate table, refreshing it when it is older than
// the configured TTL. A failed refresh keeps the previous snapshot and marks it
// stale instead of failing the request.
func (s *exchangeRateService) Snapshot(ctx context.Context) (*RateSnapshot, error) {
	s.mu.RLock()
	current := cloneSnapshot(s.snapshot)
	lastAttempt := s.lastAttempt
	s.mu.RUnlock()

	isFresh := !current.UpdatedAt.IsZero() && time.Since(current.UpdatedAt) < s.ttl
	if isFresh {
		return &current, nil
	}

	attemptDue := lastAttempt.IsZero() || time.Since(lastAttempt) >= s.ttl
	if !attemptDue {
		return &current, nil
	}

	if err := s.Refresh(ctx); err == nil {
		s.mu.RLock()
		defer s.mu.RUnlock()
		out := cloneSnapshot(s.snapshot)
		return &out, nil
	} else {
		log.Printf("exchange rates: refresh failed, using cached rates: %v", err)
	}

	s.mu.Lock()
	s.snapshot.Stale = true
	out := cloneSnapshot(s.snapshot)
	s.mu.Unlock()

	return &out, nil
}

// Refresh fetches all supported rates from exchangerate.dev. Rates are stored
// relative to USD so any supported pair can be derived from one snapshot.
func (s *exchangeRateService) Refresh(ctx context.Context) error {
	if s.apiKey == "" {
		return fmt.Errorf("%w: EXCHANGERATE_API_KEY is not configured", ErrRatesUnavailable)
	}

	s.refreshMu.Lock()
	defer s.refreshMu.Unlock()

	// Another caller may have refreshed while this one waited for the lock.
	s.mu.RLock()
	stillFresh := !s.snapshot.UpdatedAt.IsZero() && time.Since(s.snapshot.UpdatedAt) < s.ttl
	s.mu.RUnlock()
	if stillFresh {
		return nil
	}

	s.mu.Lock()
	s.lastAttempt = time.Now()
	s.mu.Unlock()

	requestCtx, cancel := context.WithTimeout(ctx, exchangeRateHTTPTimeout)
	defer cancel()

	url := fmt.Sprintf("%s/latest/%s?symbols=%s,%s,%s",
		s.baseURL, CurrencyUSD, CurrencyKES, CurrencyEUR, CurrencyGBP)
	req, err := http.NewRequestWithContext(requestCtx, http.MethodGet, url, nil)
	if err != nil {
		return fmt.Errorf("exchange rates: build request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+s.apiKey)
	req.Header.Set("Accept", "application/json")

	resp, err := s.client.Do(req)
	if err != nil {
		return fmt.Errorf("exchange rates: request failed: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return fmt.Errorf("exchange rates: read response: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("exchange rates: upstream returned %s", resp.Status)
	}

	var payload struct {
		Result string             `json:"result"`
		Base   string             `json:"base"`
		Rates  map[string]float64 `json:"rates"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return fmt.Errorf("exchange rates: decode response: %w", err)
	}
	if payload.Result != "success" {
		return fmt.Errorf("exchange rates: upstream result was %q", payload.Result)
	}

	rates := map[string]float64{}
	for _, code := range SupportedCurrencies {
		if code == CurrencyUSD {
			continue
		}
		rate, ok := payload.Rates[code]
		if !ok || rate <= 0 || math.IsNaN(rate) || math.IsInf(rate, 0) {
			return fmt.Errorf("exchange rates: missing or invalid rate for %s", code)
		}
		rates[code] = rate
	}
	rates[CurrencyUSD] = 1

	snapshot := RateSnapshot{
		Base:      CurrencyUSD,
		Rates:     rates,
		UpdatedAt: time.Now().UTC(),
		Stale:     false,
		Available: true,
		Source:    "exchangerate.dev",
	}

	s.mu.Lock()
	s.snapshot = cloneSnapshot(snapshot)
	s.mu.Unlock()

	if err := s.persist(snapshot); err != nil {
		log.Printf("exchange rates: could not persist snapshot: %v", err)
	}

	return nil
}

func (s *exchangeRateService) persist(snapshot RateSnapshot) error {
	if s.repo == nil {
		return nil
	}

	encoded, err := json.Marshal(snapshot.Rates)
	if err != nil {
		return err
	}

	return s.repo.Save(&models.ExchangeRateSnapshot{
		Base:      snapshot.Base,
		RatesJSON: string(encoded),
		UpdatedAt: snapshot.UpdatedAt,
	})
}

// Start refreshes rates in the background for the lifetime of ctx.
func (s *exchangeRateService) Start(ctx context.Context) {
	go func() {
		ticker := time.NewTicker(s.ttl)
		defer ticker.Stop()

		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				if err := s.Refresh(ctx); err != nil {
					log.Printf("exchange rates: periodic refresh failed: %v", err)
				}
			}
		}
	}()
}

// Convert converts an amount using the latest available snapshot. Conversion is
// read-only and rounds to two decimal places using integer minor units.
func (s *exchangeRateService) Convert(amount float64, from, to string) (float64, error) {
	s.mu.RLock()
	rates := cloneRates(s.snapshot.Rates)
	s.mu.RUnlock()

	return ConvertWithRates(amount, from, to, rates)
}

// ConvertWithRates applies rates expressed as units per USD.
func ConvertWithRates(amount float64, from, to string, rates map[string]float64) (float64, error) {
	from = NormalizeCurrency(from)
	to = NormalizeCurrency(to)

	if !IsSupportedCurrency(from) || !IsSupportedCurrency(to) {
		return 0, ErrUnsupportedCurrency
	}
	if from == to {
		return amount, nil
	}

	fromRate, ok := rates[from]
	if !ok || fromRate <= 0 {
		return 0, fmt.Errorf("%w: no rate for %s", ErrRatesUnavailable, from)
	}
	toRate, ok := rates[to]
	if !ok || toRate <= 0 {
		return 0, fmt.Errorf("%w: no rate for %s", ErrRatesUnavailable, to)
	}

	amountMinor := math.Round(amount * 100)
	convertedMinor := math.Round(amountMinor * toRate / fromRate)
	return convertedMinor / 100, nil
}

func IsSupportedCurrency(code string) bool {
	code = NormalizeCurrency(code)
	for _, supported := range SupportedCurrencies {
		if code == supported {
			return true
		}
	}
	return false
}

func NormalizeCurrency(code string) string {
	return strings.ToUpper(strings.TrimSpace(code))
}

func hasSupportedRates(rates map[string]float64) bool {
	for _, code := range SupportedCurrencies {
		if code == CurrencyUSD {
			continue
		}
		if rate, ok := rates[code]; !ok || rate <= 0 {
			return false
		}
	}
	return true
}

func cloneRates(rates map[string]float64) map[string]float64 {
	clone := make(map[string]float64, len(rates))
	for code, rate := range rates {
		clone[code] = rate
	}
	return clone
}

func cloneSnapshot(snapshot RateSnapshot) RateSnapshot {
	snapshot.Rates = cloneRates(snapshot.Rates)
	return snapshot
}
