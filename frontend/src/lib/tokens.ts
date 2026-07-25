import type { Sport, SkillLevel } from '@/types/api'

/**
 * Discipline colours are locked by the spec (§3, §8): soccer is the blue family,
 * boxing is the red/maroon family, in every chart, badge and chip. They are the
 * same hex in light and dark so a screenshot is unambiguous either way.
 */
export const SPORT_COLOR: Record<Sport, string> = {
  soccer: '#1877E0',
  boxing: '#B71C1C',
}

/** Softer variants for fills/backgrounds behind text. */
export const SPORT_TINT: Record<Sport, string> = {
  soccer: 'rgba(24, 119, 224, 0.14)',
  boxing: 'rgba(183, 28, 28, 0.16)',
}

export const SPORTS: Sport[] = ['soccer', 'boxing']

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

/** Level gradients from spec §3, used on level chips and level breakdowns. */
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
  { ru: 'Руки', en: 'Hands' },
  { ru: 'Корпус', en: 'Body' },
  { ru: 'Атака', en: 'Attack' },
  { ru: 'Разминка', en: 'Warm-up' },
  { ru: 'Боксёрский мешок', en: 'Heavy bag' },
  { ru: 'Защита', en: 'Defense' },
  { ru: 'Пас', en: 'Passing' },
  { ru: 'Слабая нога', en: 'Weak foot' },
  { ru: 'Кардио', en: 'Cardio' },
  { ru: 'Работа ног', en: 'Footwork' },
  { ru: 'Выносливость', en: 'Endurance' },
  { ru: 'Медленный темп', en: 'Slow tempo' },
  { ru: 'Быстрый темп', en: 'Fast tempo' },
  { ru: 'До 10 минут', en: 'Under 10 min' },
]

const TAG_EN = new Map(CANONICAL_TAGS.map((t) => [t.ru, t.en]))

/** Tags are stored in RU; render EN when the UI language is EN. */
export function tagLabel(ru: string, lang: string): string {
  return lang.startsWith('en') ? (TAG_EN.get(ru) ?? ru) : ru
}

/** Chart palette for non-discipline breakdowns (platform, language, country). */
export const NEUTRAL_SERIES = ['#22E06B', '#1877E0', '#E08A00', '#7E57C2', '#2E8B7F', '#C2185B']

export const BRAND = {
  green: '#22E06B',
  gradientFrom: '#2BF07C',
  gradientTo: '#10B457',
}
