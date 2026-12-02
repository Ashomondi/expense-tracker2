// Vercel proxies /api/* to the hosted backend. Keeping API_BASE empty makes
// browser requests same-origin, such as /api/login and /api/me.
export const API_BASE = '';
