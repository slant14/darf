import { BadgeCheck, Crown, Library, Lock, QrCode, Shield, Users } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { Badge } from '@/components/ui/badge'
import { cn } from '@/lib/utils'
import { levelGradientCss, tagLabel } from '@/lib/tokens'
import type {
  AccountStatus,
  CodeStatus,
  OrderStatus,
  RequestStatus,
  Role,
  SkillLevel,
  StudentStatus,
  VideoStatus,
} from '@/types/api'

type Variant = 'default' | 'brand' | 'success' | 'warning' | 'danger' | 'muted' | 'outline'

/** Level chip carrying the level's gradient. */
export function LevelBadge({ level, className }: { level: SkillLevel; className?: string }) {
  const { t } = useTranslation()
  return (
    <span
      className={cn(
        'inline-flex items-center rounded-chip px-2.5 py-0.5 text-xs font-medium text-white',
        className,
      )}
      style={{ backgroundImage: levelGradientCss(level) }}
    >
      {t(`levels.${level}`)}
    </span>
  )
}

const VIDEO_STATUS_VARIANT: Record<VideoStatus, Variant> = {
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

const ACCOUNT_STATUS_VARIANT: Record<AccountStatus, Variant> = {
  active: 'success',
  pending: 'warning',
  suspended: 'danger',
}

export function AccountStatusBadge({ status }: { status: AccountStatus }) {
  const { t } = useTranslation()
  return <Badge variant={ACCOUNT_STATUS_VARIANT[status]}>{t(`accountStatus.${status}`)}</Badge>
}

const STUDENT_STATUS_VARIANT: Record<StudentStatus, Variant> = {
  active: 'success',
  invited: 'warning',
  inactive: 'muted',
}

export function StudentStatusBadge({ status }: { status: StudentStatus }) {
  const { t } = useTranslation()
  return <Badge variant={STUDENT_STATUS_VARIANT[status]}>{t(`studentStatus.${status}`)}</Badge>
}

const CODE_STATUS_VARIANT: Record<CodeStatus, Variant> = {
  issued: 'warning',
  active: 'success',
  revoked: 'danger',
  replaced: 'muted',
}

export function CodeStatusBadge({ status }: { status: CodeStatus }) {
  const { t } = useTranslation()
  return (
    <Badge variant={CODE_STATUS_VARIANT[status]}>
      <QrCode className="h-3.5 w-3.5" />
      {t(`codeStatus.${status}`)}
    </Badge>
  )
}

const ORDER_STATUS_VARIANT: Record<OrderStatus, Variant> = {
  pending: 'warning',
  paid: 'success',
  cancelled: 'muted',
}

export function OrderStatusBadge({ status }: { status: OrderStatus }) {
  const { t } = useTranslation()
  return <Badge variant={ORDER_STATUS_VARIANT[status]}>{t(`orderStatus.${status}`)}</Badge>
}

const REQUEST_STATUS_VARIANT: Record<RequestStatus, Variant> = {
  draft: 'muted',
  submitted: 'warning',
  in_review: 'warning',
  quoted: 'brand',
  accepted: 'success',
  declined: 'danger',
  delivered: 'success',
}

export function RequestStatusBadge({ status }: { status: RequestStatus }) {
  const { t } = useTranslation()
  return <Badge variant={REQUEST_STATUS_VARIANT[status]}>{t(`requestStatus.${status}`)}</Badge>
}

export function RoleBadge({ role }: { role: Role }) {
  const { t } = useTranslation()
  if (role === 'admin') {
    return (
      <Badge variant="brand">
        <Shield className="h-3.5 w-3.5" />
        {t('roles.admin')}
      </Badge>
    )
  }
  if (role === 'owner') {
    return (
      <Badge variant="default">
        <Crown className="h-3.5 w-3.5" />
        {t('roles.owner')}
      </Badge>
    )
  }
  return (
    <Badge variant="muted">
      <Users className="h-3.5 w-3.5" />
      {t('roles.staff')}
    </Badge>
  )
}

export function PlanBadge({ plan }: { plan: 'monthly' | 'yearly' }) {
  const { t } = useTranslation()
  return <Badge variant={plan === 'yearly' ? 'brand' : 'default'}>{t(`plans.${plan}`)}</Badge>
}

/** Where a training came from: the shared DARF library or the club itself. */
export function SourceBadge({ isGeneral }: { isGeneral: boolean }) {
  const { t } = useTranslation()
  return isGeneral ? (
    <Badge variant="outline">
      <Library className="h-3.5 w-3.5" />
      {t('videos.generalBadge')}
    </Badge>
  ) : (
    <Badge variant="brand">
      <BadgeCheck className="h-3.5 w-3.5" />
      {t('videos.clubBadge')}
    </Badge>
  )
}

export function ComplexityBadge({ complexity }: { complexity: 'standard' | 'advanced' | 'expert' }) {
  const { t } = useTranslation()
  const variant: Variant =
    complexity === 'expert' ? 'danger' : complexity === 'advanced' ? 'warning' : 'muted'
  return (
    <Badge variant={variant}>
      <Lock className="h-3.5 w-3.5" />
      {t(`complexity.${complexity}`)}
    </Badge>
  )
}

export function TagList({ tags, max }: { tags: string[]; max?: number }) {
  const { i18n, t } = useTranslation()
  if (tags.length === 0)
    return <span className="text-xs text-muted-foreground">{t('videos.noTags')}</span>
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
