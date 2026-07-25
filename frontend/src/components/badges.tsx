import { BadgeCheck, Crown, Lock, Unlock } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { Badge } from '@/components/ui/badge'
import { cn } from '@/lib/utils'
import { SPORT_COLOR, SPORT_TINT, levelGradientCss, tagLabel } from '@/lib/tokens'
import type { AccountStatus, SkillLevel, Sport, VideoStatus } from '@/types/api'

/** Discipline chip — blue for soccer, red for boxing, without exception. */
export function SportBadge({ sport, className }: { sport: Sport; className?: string }) {
  const { t } = useTranslation()
  return (
    <span
      className={cn('inline-flex items-center gap-1.5 rounded-chip px-2.5 py-0.5 text-xs font-medium', className)}
      style={{ backgroundColor: SPORT_TINT[sport], color: SPORT_COLOR[sport] }}
    >
      <span className="h-1.5 w-1.5 rounded-full" style={{ backgroundColor: SPORT_COLOR[sport] }} />
      {t(`sports.${sport}`)}
    </span>
  )
}

/** Level chip carrying the level's gradient from spec §3. */
export function LevelBadge({ level, className }: { level: SkillLevel; className?: string }) {
  const { t } = useTranslation()
  return (
    <span
      className={cn('inline-flex items-center rounded-chip px-2.5 py-0.5 text-xs font-medium text-white', className)}
      style={{ backgroundImage: levelGradientCss(level) }}
    >
      {t(`levels.${level}`)}
    </span>
  )
}

const VIDEO_STATUS_VARIANT: Record<VideoStatus, 'default' | 'brand' | 'success' | 'warning' | 'danger' | 'muted'> = {
  draft: 'muted',
  uploading: 'warning',
  processing: 'warning',
  ready: 'default',
  published: 'success',
  archived: 'muted',
  rejected: 'danger',
  failed: 'danger',
}

export function VideoStatusBadge({ status }: { status: VideoStatus }) {
  const { t } = useTranslation()
  return <Badge variant={VIDEO_STATUS_VARIANT[status]}>{t(`videoStatus.${status}`)}</Badge>
}

const ACCOUNT_STATUS_VARIANT: Record<AccountStatus, 'success' | 'warning' | 'danger'> = {
  active: 'success',
  pending: 'warning',
  suspended: 'danger',
}

export function AccountStatusBadge({ status }: { status: AccountStatus }) {
  const { t } = useTranslation()
  return <Badge variant={ACCOUNT_STATUS_VARIANT[status]}>{t(`accountStatus.${status}`)}</Badge>
}

export function VerifiedBadge({ verified }: { verified: boolean }) {
  const { t } = useTranslation()
  if (!verified) return null
  return (
    <Badge variant="brand" title={t('profile.verified')}>
      <BadgeCheck className="h-3.5 w-3.5" />
      <span className="sr-only">{t('profile.verified')}</span>
    </Badge>
  )
}

export function RoleBadge({ role }: { role: 'instructor' | 'admin' }) {
  const { t } = useTranslation()
  if (role !== 'admin') return <Badge variant="muted">{t('roles.instructor')}</Badge>
  return (
    <Badge variant="brand">
      <Crown className="h-3.5 w-3.5" />
      {t('roles.admin')}
    </Badge>
  )
}

export function AccessBadge({ isFree }: { isFree: boolean }) {
  const { t } = useTranslation()
  return isFree ? (
    <Badge variant="outline">
      <Unlock className="h-3.5 w-3.5" />
      {t('videos.free')}
    </Badge>
  ) : (
    <Badge variant="warning">
      <Lock className="h-3.5 w-3.5" />
      {t('videos.premium')}
    </Badge>
  )
}

export function TagList({ tags, max }: { tags: string[]; max?: number }) {
  const { i18n, t } = useTranslation()
  if (tags.length === 0) return <span className="text-xs text-muted-foreground">{t('videos.noTags')}</span>
  const shown = max ? tags.slice(0, max) : tags
  const rest = tags.length - shown.length
  return (
    <div className="flex flex-wrap gap-1.5">
      {shown.map((tag) => (
        <Badge key={tag} variant="outline">
          {tagLabel(tag, i18n.language)}
        </Badge>
      ))}
      {rest > 0 && <Badge variant="muted">+{rest}</Badge>}
    </div>
  )
}
