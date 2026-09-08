/**
 * Display formatting. Spec §8 asks for compact big numbers (12.4K) and
 * human watch time (3.1h). Locale-aware where it matters; RU and EN both use
 * the same numeric shapes so charts stay readable after a language toggle.
 */

/** 12 400 → "12.4K", 3 100 000 → "3.1M". Below 1000 the raw number is kept. */
export function compactNumber(n: number): string {
  if (!Number.isFinite(n)) return '—'
  const abs = Math.abs(n)
  if (abs < 1000) return String(Math.round(n))
  if (abs < 1_000_000) return trim(n / 1000) + 'K'
  if (abs < 1_000_000_000) return trim(n / 1_000_000) + 'M'
  return trim(n / 1_000_000_000) + 'B'
}

function trim(v: number): string {
  // One decimal, but drop a trailing ".0" so 12.0K reads as 12K.
  const s = v.toFixed(1)
  return s.endsWith('.0') ? s.slice(0, -2) : s
}

/** Total watch time: "3.1h", "24m", "45s". */
export function watchTime(seconds: number): string {
  if (!Number.isFinite(seconds) || seconds <= 0) return '0s'
  if (seconds < 60) return `${Math.round(seconds)}s`
  if (seconds < 3600) return `${Math.round(seconds / 60)}m`
  const hours = seconds / 3600
  if (hours < 10) return `${trim(hours)}h`
  return `${compactNumber(Math.round(hours))}h`
}

/** Video length / average watch time: "7:32", "1:04:11". */
export function clock(seconds: number): string {
  if (!Number.isFinite(seconds) || seconds < 0) return '0:00'
  const total = Math.round(seconds)
  const h = Math.floor(total / 3600)
  const m = Math.floor((total % 3600) / 60)
  const s = total % 60
  const mm = h > 0 ? String(m).padStart(2, '0') : String(m)
  return h > 0 ? `${h}:${mm}:${String(s).padStart(2, '0')}` : `${mm}:${String(s).padStart(2, '0')}`
}

/** The API already returns percentages as 0..100. */
export function percent(value: number, digits = 1): string {
  if (!Number.isFinite(value)) return '—'
  return `${value.toFixed(digits)}%`
}

/** Retention/ratio values that arrive as 0..1. */
export function ratio(value: number, digits = 0): string {
  if (!Number.isFinite(value)) return '—'
  return `${(value * 100).toFixed(digits)}%`
}

export function rating(value: number): string {
  if (!Number.isFinite(value) || value <= 0) return '—'
  return value.toFixed(2)
}

/** Signed delta for KPI comparisons: "+12.4%" / "−3.1%" / "—" when no baseline. */
export function delta(pct: number | null | undefined): string {
  if (pct === null || pct === undefined || !Number.isFinite(pct)) return '—'
  const sign = pct > 0 ? '+' : pct < 0 ? '−' : ''
  return `${sign}${Math.abs(pct).toFixed(1)}%`
}

export function deltaTone(pct: number | null | undefined): 'up' | 'down' | 'flat' {
  if (pct === null || pct === undefined || !Number.isFinite(pct) || pct === 0) return 'flat'
  return pct > 0 ? 'up' : 'down'
}

export function formatDate(iso: string, lang: string): string {
  const d = new Date(iso)
  if (Number.isNaN(d.getTime())) return '—'
  return new Intl.DateTimeFormat(lang.startsWith('en') ? 'en-GB' : 'ru-RU', {
    day: 'numeric',
    month: 'short',
    year: 'numeric',
  }).format(d)
}

/** Compact axis labels for time series ("14 июл" / "14 Jul"). */
export function formatDateShort(iso: string, lang: string): string {
  const d = new Date(iso)
  if (Number.isNaN(d.getTime())) return ''
  return new Intl.DateTimeFormat(lang.startsWith('en') ? 'en-GB' : 'ru-RU', {
    day: 'numeric',
    month: 'short',
  }).format(d)
}

export function formatBytes(bytes: number): string {
  if (bytes < 1024) return `${bytes} B`
  if (bytes < 1024 ** 2) return `${(bytes / 1024).toFixed(0)} KB`
  if (bytes < 1024 ** 3) return `${(bytes / 1024 ** 2).toFixed(1)} MB`
  return `${(bytes / 1024 ** 3).toFixed(2)} GB`
}

/** Picks the EN string when the UI is EN and one exists; RU is the fallback. */
export function bilingual(
  pair: { ru: string; en: string | null } | { ru: string | null; en: string | null },
  lang: string,
): string {
  if (lang.startsWith('en') && pair.en) return pair.en
  return pair.ru ?? ''
}

/** Prices travel as integer cents; render them as "$112.50". */
export function money(cents: number): string {
  if (!Number.isFinite(cents)) return '—'
  const sign = cents < 0 ? '-' : ''
  const abs = Math.abs(Math.round(cents))
  return `${sign}$${Math.floor(abs / 100).toLocaleString('en-US')}.${String(abs % 100).padStart(2, '0')}`
}

/** Training time on a leaderboard row: "3 h 20 m", "45 m", "50 s". */
export function duration(seconds: number): string {
  if (!Number.isFinite(seconds) || seconds <= 0) return '0'
  if (seconds < 60) return `${Math.round(seconds)}s`
  const minutes = Math.round(seconds / 60)
  if (minutes < 60) return `${minutes}m`
  const hours = Math.floor(minutes / 60)
  const rest = minutes % 60
  return rest === 0 ? `${hours}h` : `${hours}h ${rest}m`
}

/** "3 days ago" style recency for last-active columns. */
export function relativeDays(iso: string | null, lang: string): string {
  if (!iso) return '—'
  const d = new Date(iso)
  if (Number.isNaN(d.getTime())) return '—'
  const days = Math.floor((Date.now() - d.getTime()) / 86_400_000)
  const rtf = new Intl.RelativeTimeFormat(lang.startsWith('en') ? 'en' : 'ru', { numeric: 'auto' })
  if (days <= 0) return rtf.format(0, 'day')
  return rtf.format(-days, 'day')
}
