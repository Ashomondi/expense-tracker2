export type CurrencyCode = 'KES' | 'USD' | 'EUR' | 'GBP';

export interface CurrencyOption {
  code: CurrencyCode;
  label: string;
  symbol: string;
}

export const SUPPORTED_CURRENCIES: CurrencyOption[] = [
  { code: 'KES', label: 'Kenyan Shilling', symbol: 'KSh' },
  { code: 'USD', label: 'US Dollar', symbol: '$' },
  { code: 'EUR', label: 'Euro', symbol: '€' },
  { code: 'GBP', label: 'Pound Sterling', symbol: '£' },
];

export const CURRENCY_CODES: CurrencyCode[] = SUPPORTED_CURRENCIES.map((currency) => currency.code);

// Local fallback only. The backend snapshot is the source of truth.
export const FALLBACK_RATES: Record<CurrencyCode, number> = {
  USD: 1,
  KES: 130,
  EUR: 0.92,
  GBP: 0.77,
};

export interface ExchangeRatesPayload {
  base: string;
  rates: Record<string, number>;
  updated_at: string;
  stale: boolean;
  available: boolean;
  source: string;
}

export const normalizeCurrency = (currency: string | undefined, fallback: CurrencyCode = 'KES'): CurrencyCode => {
  const normalized = (currency || '').trim().toUpperCase();
  return CURRENCY_CODES.includes(normalized as CurrencyCode) ? (normalized as CurrencyCode) : fallback;
};

export const currencySymbol = (currency: string | undefined): string =>
  SUPPORTED_CURRENCIES.find((option) => option.code === normalizeCurrency(currency))?.symbol || 'KSh';

export const convertAmount = (
  value: number,
  fromCurrency: string | undefined,
  toCurrency: string | undefined,
  rates: Record<string, number>,
): number => {
  const from = normalizeCurrency(fromCurrency);
  const to = normalizeCurrency(toCurrency);
  if (from === to) return value;

  const fromRate = rates[from] || FALLBACK_RATES[from];
  const toRate = rates[to] || FALLBACK_RATES[to];
  if (!fromRate || !toRate) return value;

  return Math.round(((value * toRate) / fromRate) * 100) / 100;
};

export const formatCurrency = (value: number, currency: string | undefined = 'KES'): string =>
  new Intl.NumberFormat('en-KE', {
    style: 'currency',
    currency: normalizeCurrency(currency),
    maximumFractionDigits: 2,
  }).format(value);
