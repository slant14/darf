import type { MetricKey, SkillLevel } from '@/types/api'

/**
 * Club kit colours. Football clubs identify by their colours, so the palette is
 * the popular kit families rather than a generic colour picker — a club picks
 * "red and black" in one click and the whole portal follows.
 * Each preset pairs a primary with a dark secondary that stays readable behind
 * white text in both themes.
 */
export interface ClubColorPreset {
  key: string
  primary: string
  secondary: string
}

export const CLUB_COLOR_PRESETS: ClubColorPreset[] = [
  { key: 'blue', primary: '#1877E0', secondary: '#0B1F3A' },
  { key: 'red', primary: '#D32F2F', secondary: '#161616' },
  { key: 'crimson', primary: '#B71C1C', secondary: '#2A0A0A' },
  { key: 'green', primary: '#1E8E3E', secondary: '#0B2A16' },
  { key: 'sky', primary: '#2FA8E0', secondary: '#0A2A3A' },
  { key: 'navy', primary: '#1B3A6B', secondary: '#0A1730' },
  { key: 'black', primary: '#2B2B2B', secondary: '#050505' },
  { key: 'gold', primary: '#E0A400', secondary: '#2A1E00' },
  { key: 'orange', primary: '#E8590C', secondary: '#2B1000' },
  { key: 'purple', primary: '#6A3AB2', secondary: '#1F0E3A' },
  { key: 'maroon', primary: '#7B1E3A', secondary: '#2A0A16' },
  { key: 'teal', primary: '#12857E', secondary: '#062B29' },
  { key: 'pink', primary: '#D81B60', secondary: '#2E0A1C' },
]

export const DEFAULT_CLUB_COLORS = CLUB_COLOR_PRESETS[0]

/** Skill levels in their canonical 1..5 order. */
export const SKILL_LEVELS: SkillLevel[] = [
  'novice',
  'beginner',
  'intermediate',
  'advanced',
  'expert',
]

export const LEVEL_ORDER: Record<SkillLevel, number> = {
  novice: 1,
  beginner: 2,
  intermediate: 3,
  advanced: 4,
  expert: 5,
}

/** Level gradients, used on level chips and level breakdowns. */
export const LEVEL_GRADIENT: Record<SkillLevel, [string, string]> = {
  novice: ['#3A6EA5', '#1B3A57'],
  beginner: ['#7E57C2', '#4527A0'],
  intermediate: ['#2E8B7F', '#155249'],
  advanced: ['#E08A00', '#8A5300'],
  expert: ['#C2185B', '#7A0E39'],
}

export function levelGradientCss(level: SkillLevel): string {
  const [from, to] = LEVEL_GRADIENT[level]
  return `linear-gradient(135deg, ${from} 0%, ${to} 100%)`
}

/** The single colour to use when a level needs one (charts, dots). */
export function levelColor(level: SkillLevel): string {
  return LEVEL_GRADIENT[level][0]
}

/**
 * Closed tag vocabulary — must stay identical to `domain.CanonicalTags` in the
 * backend, which rejects anything outside this set. RU is canonical.
 */
export const CANONICAL_TAGS: Array<{ ru: string; en: string }> = [
  { ru: 'Пас', en: 'Passing' },
  { ru: 'Приём мяча', en: 'First touch' },
  { ru: 'Дриблинг', en: 'Dribbling' },
  { ru: 'Удар по воротам', en: 'Finishing' },
  { ru: 'Слабая нога', en: 'Weak foot' },
  { ru: 'Работа ног', en: 'Footwork' },
  { ru: 'Защита', en: 'Defending' },
  { ru: 'Атака', en: 'Attacking' },
  { ru: 'Стандарты', en: 'Set pieces' },
  { ru: 'Вратарь', en: 'Goalkeeping' },
  { ru: 'Разминка', en: 'Warm-up' },
  { ru: 'Кардио', en: 'Cardio' },
  { ru: 'Выносливость', en: 'Endurance' },
  { ru: 'Скорость', en: 'Speed' },
  { ru: 'Медленный темп', en: 'Slow tempo' },
  { ru: 'Быстрый темп', en: 'Fast tempo' },
  { ru: 'До 10 минут', en: 'Under 10 min' },
]

const TAG_EN = new Map(CANONICAL_TAGS.map((t) => [t.ru, t.en]))

/** Tags are stored in RU; render EN when the UI language is EN. */
export function tagLabel(ru: string, lang: string): string {
  return lang.startsWith('en') ? (TAG_EN.get(ru) ?? ru) : ru
}

/** Chart palette for breakdowns that carry no colour of their own. */
export const NEUTRAL_SERIES = ['#22E06B', '#1877E0', '#E08A00', '#7E57C2', '#2E8B7F', '#C2185B']

/** Where a training came from: the DARF library or the club's own trainers. */
export const SOURCE_COLOR: Record<string, string> = {
  general: '#7E57C2',
  club: '#22E06B',
}

export const BRAND = {
  green: '#22E06B',
  gradientFrom: '#2BF07C',
  gradientTo: '#10B457',
}

/**
 * The metrics the portal is allowed to show. Every one of them has a plain
 * explanation behind the ⓘ icon, because "completion rate" and "avg session"
 * mean nothing to a club owner until someone says what they count.
 */
export const CLUB_KPIS: MetricKey[] = [
  'practices',
  'active_students',
  'training_time',
  'completion_rate',
]

export const SECONDARY_KPIS: MetricKey[] = [
  'videos_watched',
  'avg_practices_per_student',
  'avg_session_time',
  'avg_rating',
]

export const CHART_METRICS: MetricKey[] = [
  'practices',
  'training_time',
  'active_students',
  'starts',
  'videos_watched',
  'points',
]
