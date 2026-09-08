/**
 * Wire types — these mirror the Go DTOs in `backend/internal/view` and the
 * handler-local response structs. Keep them in sync by hand: the API is
 * snake_case JSON with a `{error:{code,message,details}}` failure envelope.
 */

export type BillingPlan = 'monthly' | 'yearly'

export type SkillLevel = 'novice' | 'beginner' | 'intermediate' | 'advanced' | 'expert'

/** owner/staff belong to a club; admin is DARF platform staff. */
export type Role = 'owner' | 'staff' | 'admin'

export type AccountStatus = 'pending' | 'active' | 'suspended'

export type StudentStatus = 'invited' | 'active' | 'inactive'

export type CodeStatus = 'issued' | 'active' | 'revoked' | 'replaced'

export type CodeReason = 'initial' | 'device_change' | 'lost' | 'other'

export type OrderStatus = 'pending' | 'paid' | 'cancelled'

export type RequestStatus =
  | 'draft'
  | 'submitted'
  | 'in_review'
  | 'quoted'
  | 'accepted'
  | 'declined'
  | 'delivered'

export type Complexity = 'standard' | 'advanced' | 'expert'

export type MessageSender = 'platform' | 'club'

export type VideoStatus =
  | 'draft'
  | 'uploading'
  | 'processing'
  | 'ready'
  | 'published'
  | 'archived'
  | 'rejected'
  | 'failed'

export interface Bilingual {
  ru: string
  en: string | null
}

export interface BilingualNullable {
  ru: string | null
  en: string | null
}

export interface Page<T> {
  items: T[]
  next_cursor: string | null
}

// ---- club & accounts --------------------------------------------------------

export interface Club {
  id: string
  name: string
  primary_color: string
  secondary_color: string
  logo_url: string | null
  city: string | null
  plan: BillingPlan
  plan_started_at: string
  status: AccountStatus
  created_at: string
  updated_at: string
}

export interface AdminClub extends Club {
  owner_name: string
  owner_email: string
  student_count: number
  active_students: number
  codes_issued: number
  credit_balance: number
  video_count: number
}

export interface User {
  id: string
  club_id: string | null
  email?: string
  name: string
  role: Role
  status: AccountStatus
  created_at: string
  updated_at: string
  club?: Club
}

export interface Trainer {
  id: string
  club_id: string
  name: string
  title: string | null
  avatar_url: string | null
  created_at: string
}

// ---- students & activation codes -------------------------------------------

export interface ActivationCode {
  id: string
  student_id: string
  student_name?: string
  code: string
  payload: string
  status: CodeStatus
  reason: CodeReason
  device_bound: boolean
  issued_at: string
  activated_at: string | null
  revoked_at: string | null
}

export interface Student {
  id: string
  club_id: string
  name: string
  squad: string | null
  status: StudentStatus
  activated_at: string | null
  created_at: string
  code?: ActivationCode
}

/** A rendered QR symbol: one "0"/"1" string per row of modules. */
export interface QRSymbol {
  payload: string
  size: number
  modules: string[]
}

export interface CodeWithQR extends ActivationCode {
  qr: QRSymbol
}

export interface StudentFilters {
  squads: string[]
  counts: { total: number; active: number; invited: number; inactive: number }
}

// ---- billing ----------------------------------------------------------------

export interface Credits {
  plan: BillingPlan
  period_quota: number
  period_key: string
  granted_total: number
  purchased_total: number
  issued_total: number
  balance: number
  unit_price_cents: number
}

export interface DiscountTier {
  MinQuantity: number
  DiscountPct: number
}

export interface Pricing {
  tiers: DiscountTier[]
  plans: Record<BillingPlan, { unit_price_cents: number; period_quota: number }>
  max_order_quantity: number
}

export interface Quote {
  plan: BillingPlan
  quantity: number
  unit_price_cents: number
  discount_pct: number
  subtotal_cents: number
  discount_cents: number
  total_cents: number
  effective_unit_cents: number
  next_tier: { min_quantity: number; discount_pct: number; missing: number } | null
}

export interface Order {
  id: string
  club_id: string
  club_name?: string
  quantity: number
  plan: BillingPlan
  unit_price_cents: number
  discount_pct: number
  subtotal_cents: number
  total_cents: number
  status: OrderStatus
  created_at: string
  paid_at: string | null
}

// ---- videos -----------------------------------------------------------------

export interface Video {
  id: string
  club_id: string | null
  trainer_id: string | null
  trainer_name: string | null
  title: Bilingual
  description: BilingualNullable
  skill_level: SkillLevel
  tags: string[]
  duration_seconds: number
  points: number
  playback_url: string | null
  thumbnail_url: string | null
  status: VideoStatus
  rejection_reason: string | null
  published_at: string | null
  created_at: string
  updated_at: string
  is_general: boolean
}

// ---- training requests & mailbox -------------------------------------------

export interface TrainingRequest {
  id: string
  club_id: string
  club_name?: string
  title: string
  description: string
  skill_level: SkillLevel
  tags: string[]
  equipment: string | null
  athletes: number | null
  playback_url: string | null
  thumbnail_url: string | null
  duration_seconds: number
  media_status: VideoStatus
  status: RequestStatus
  complexity: Complexity | null
  quoted_price_cents: number | null
  expert_notes: string | null
  reviewed_at: string | null
  created_at: string
  updated_at: string
}

export interface Message {
  id: string
  club_id: string
  request_id: string | null
  sender: MessageSender
  author_name: string | null
  subject: string
  body: string
  read_at: string | null
  created_at: string
}

// ---- analytics --------------------------------------------------------------

export interface KPI {
  value: number
  previous: number
  delta_pct: number | null
}

/** Metric keys returned in the `kpis` map. */
export type MetricKey =
  | 'practices'
  | 'training_time'
  | 'active_students'
  | 'videos_watched'
  | 'starts'
  | 'completion_rate'
  | 'avg_practices_per_student'
  | 'avg_session_time'
  | 'points'
  | 'avg_rating'

export interface DateRange {
  from: string
  to: string
  days: number
}

export interface SeriesPoint {
  date: string
  value: number
}

export interface OverviewResponse {
  range: DateRange
  kpis: Record<MetricKey, KPI>
  sparkline: SeriesPoint[]
  roster_size: number
}

export interface TimeseriesResponse {
  range: DateRange
  metric: string
  interval: 'day' | 'week' | 'month'
  points: SeriesPoint[]
}

export interface StudentRow {
  student_id: string
  name: string
  squad: string | null
  status: StudentStatus
  practices: number
  videos_watched: number
  watch_seconds: number
  points: number
  starts: number
  last_active: string | null
}

export interface LeaderboardResponse {
  range: DateRange
  items: StudentRow[]
}

export interface VideoRow {
  video_id: string
  title_ru: string
  title_en: string | null
  skill_level: SkillLevel
  thumbnail_url: string | null
  trainer_name: string | null
  is_general: boolean
  starts: number
  practices: number
  watch_seconds: number
  students: number
  completion_rate: number
}

export interface TopVideosResponse {
  range: DateRange
  items: VideoRow[]
}

export interface TrainerRow {
  trainer_id: string
  name: string
  title: string | null
  videos: number
  published: number
  practices: number
  watch_seconds: number
  students: number
  completion_rate: number
  starts: number
}

export interface TrainersResponse {
  range: DateRange
  items: TrainerRow[]
}

export interface Bucket {
  key: string
  practices: number
  watch_seconds: number
  students: number
}

export interface BreakdownsResponse {
  range: DateRange
  level: Bucket[]
  squad: Bucket[]
  source: Bucket[]
}

export interface StudentAnalyticsResponse {
  range: DateRange
  student_id: string
  kpis: Record<MetricKey, KPI>
  interval: 'day' | 'week' | 'month'
  practices_timeseries: SeriesPoint[]
  top_videos: VideoRow[]
  level: Bucket[]
}

export interface RetentionPoint {
  decile: number
  retention: number
}

export interface VideoAnalyticsResponse {
  range: DateRange
  video_id: string
  kpis: Record<MetricKey, KPI>
  retention: RetentionPoint[]
  retention_starts: number
  practices_timeseries: SeriesPoint[]
  watch_timeseries: SeriesPoint[]
  rating_distribution: number[]
}

export interface PlatformTotals {
  clubs: number
  active_clubs: number
  pending_clubs: number
  students: number
  active_students: number
  codes_issued: number
  codes_active: number
  open_requests: number
  pending_orders: number
  general_videos: number
  club_videos: number
}

export interface AdminOverviewResponse {
  range: DateRange
  kpis: Record<MetricKey, KPI>
  platform: PlatformTotals
  sparkline: SeriesPoint[]
}

// ---- request payloads -------------------------------------------------------

export interface AuthResponse {
  access_token: string
  token_type: string
  expires_in: number
  user: User
}

export interface SignupPayload {
  club_name: string
  city?: string
  plan: BillingPlan
  primary_color: string
  secondary_color: string
  name: string
  email: string
  password: string
}

export interface UpdateClubPayload {
  name?: string
  city?: string | null
  primary_color?: string
  secondary_color?: string
  logo_url?: string | null
  plan?: BillingPlan
}

export interface CreateStudentPayload {
  name: string
  squad?: string | null
  issue_code?: boolean
}

export interface UpdateStudentPayload {
  name?: string
  squad?: string | null
  status?: StudentStatus
}

export interface CreateVideoPayload {
  trainer_id?: string | null
  title_ru: string
  title_en?: string | null
  description_ru?: string | null
  description_en?: string | null
  skill_level: SkillLevel
  tags: string[]
  points: number
  general?: boolean
}

export type UpdateVideoPayload = Partial<CreateVideoPayload>

export interface CreateRequestPayload {
  title: string
  description: string
  skill_level: SkillLevel
  tags: string[]
  equipment?: string | null
  athletes?: number | null
}

export interface UploadURLResponse {
  upload_url: string
  method: string
  headers: Record<string, string>
  storage_key: string
  expires_in: number
}

export interface ThumbnailURLResponse {
  upload_url: string
  method: string
  headers: Record<string, string>
  thumbnail_url: string
  expires_in: number
}

export type AnalyticsRange = '7d' | '28d' | '90d' | 'all'
