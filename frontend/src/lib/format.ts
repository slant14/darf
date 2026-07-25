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

/** ISO 3166-1 alpha-2 → flag emoji, for the country breakdown. */
export function countryFlag(code: string): string {
  if (!/^[A-Za-z]{2}$/.test(code)) return '🏳️'
  return String.fromCodePoint(
    ...code
      .toUpperCase()
      .split('')
      .map((c) => 0x1f1e6 + c.charCodeAt(0) - 65),
  )
}
