const configuredApiBase = (import.meta.env.VITE_API_URL || '').trim().replace(/\/+$/, '');

// Endpoints in the app already begin with /api. Accept either the backend host
// or a host that already ends in /api without creating /api/api duplicates.
export const API_BASE = configuredApiBase.endsWith('/api')
  ? configuredApiBase.slice(0, -4)
  : configuredApiBase;
