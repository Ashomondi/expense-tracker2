import { useCallback, useEffect, useMemo, useState } from 'react';
import { API_BASE } from '../api';
import {
  FALLBACK_RATES,
  convertAmount,
  formatCurrency,
} from '../currency';
import type { CurrencyCode, ExchangeRatesPayload } from '../currency';

const REFRESH_INTERVAL_MS = 15 * 60 * 1000;

export interface ExchangeRates {
  rates: Record<string, number>;
  updatedAt: string | null;
  stale: boolean;
  available: boolean;
  loading: boolean;
  error: string | null;
  convert: (value: number, fromCurrency: string | undefined, toCurrency: CurrencyCode) => number;
  format: (value: number, currency?: string) => string;
  refresh: () => void;
}

export const useExchangeRates = (enabled = true): ExchangeRates => {
  const [rates, setRates] = useState<Record<string, number>>({ ...FALLBACK_RATES });
  const [updatedAt, setUpdatedAt] = useState<string | null>(null);
  const [stale, setStale] = useState(true);
  const [available, setAvailable] = useState(false);
  const [loading, setLoading] = useState(enabled);
  const [error, setError] = useState<string | null>(null);

  const fetchRates = useCallback(async () => {
    if (!enabled) return;

    setLoading(true);
    try {
      const res = await fetch(`${API_BASE}/api/exchange-rates`, {
        credentials: 'include',
      });
      if (!res.ok) {
        throw new Error(`Exchange rate request failed (${res.status})`);
      }

      const data = (await res.json()) as ExchangeRatesPayload;
      setRates({ ...FALLBACK_RATES, ...(data.rates || {}) });
      setUpdatedAt(data.updated_at || null);
      setStale(Boolean(data.stale));
      setAvailable(Boolean(data.available));
      setError(null);
    } catch (err) {
      console.error('Failed to load exchange rates:', err);
      setError('Live exchange rates are unavailable. Showing last known rates.');
      setStale(true);
    } finally {
      setLoading(false);
    }
  }, [enabled]);

  useEffect(() => {
    if (!enabled) {
      setLoading(false);
      return;
    }

    fetchRates();
    const timer = window.setInterval(fetchRates, REFRESH_INTERVAL_MS);
    return () => window.clearInterval(timer);
  }, [enabled, fetchRates]);

  const convert = useCallback(
    (value: number, fromCurrency: string | undefined, toCurrency: CurrencyCode) =>
      convertAmount(value, fromCurrency, toCurrency, rates),
    [rates],
  );

  const format = useCallback((value: number, currency = 'KES') => formatCurrency(value, currency), []);

  return useMemo(
    () => ({
      rates,
      updatedAt,
      stale,
      available,
      loading,
      error,
      convert,
      format,
      refresh: fetchRates,
    }),
    [rates, updatedAt, stale, available, loading, error, convert, format, fetchRates],
  );
};
