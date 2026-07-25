/**
 * Wire types — these mirror the Go DTOs in `backend/internal/view` and the
 * handler-local response structs. Keep them in sync by hand: the API is
 * snake_case JSON with a `{error:{code,message,details}}` failure envelope.
 */

export type Sport = 'soccer' | 'boxing'

export type SkillLevel = 'novice' | 'beginner' | 'intermediate' | 'advanced' | 'expert'

export type Role = 'instructor' | 'admin'

export type AccountStatus = 'pending' | 'active' | 'suspended'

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

export interface Instructor {
  id: string
  email?: string
  name: Bilingual
  sport: Sport
  bio: BilingualNullable
  avatar_url: string | null
  accent_color: string
  verified: boolean
  role: Role
  status: AccountStatus
  created_at: string
  updated_at: string
}

export interface Video {
  id: string
  instructor_id: string
  title: Bilingual
  description: BilingualNullable
  sport: Sport
  skill_level: SkillLevel
  tags: string[]
  duration_seconds: number
  points: number
  is_free: boolean
  playback_url: string | null
  hls_url: string | null
  thumbnail_url: string | null
  status: VideoStatus
  rejection_reason: string | null
  published_at: string | null
  created_at: string
  updated_at: string
}

export interface Page<T> {
  items: T[]
  next_cursor: string | null
}

export interface AuthResponse {
  access_token: string
  token_type: string
  expires_in: number
  instructor: Instructor
}

// ---- analytics --------------------------------------------------------------

export interface KPI {
  value: number
  previous: number
  delta_pct: number | null
}

/** Metric keys returned in the `kpis` map by /analytics/overview. */
export type MetricKey =
  | 'views'
  | 'watch_time'
  | 'unique_viewers'
  | 'impressions'
  | 'completes'
  | 'likes'
  | 'shares'
  | 'followers_gained'
  | 'completion_rate'
  | 'avg_watch_percent'
  | 'avg_rating'
  | 'ctr'
  | 'avg_watch_time'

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
}

export interface TimeseriesResponse {
  range: DateRange
  metric: string
  interval: 'day' | 'week' | 'month'
  points: SeriesPoint[]
}

export interface TopVideoRow {
  video_id: string
  title_ru: string
  title_en: string | null
  sport: Sport
  skill_level: SkillLevel
  thumbnail_url: string | null
  instructor_id: string
  instructor_name_ru: string
  views: number
  watch_seconds: number
  completes: number
  completion_rate: number
}

export interface TopVideosResponse {
  range: DateRange
  items: TopVideoRow[]
}

export interface Bucket {
  key: string
  views: number
  watch_seconds: number
  completes: number
}

export interface Audience {
  sport: Bucket[]
  skill_level: Bucket[]
  platform: Bucket[]
  language: Bucket[]
  country: Bucket[]
}

export interface AudienceResponse {
  range: DateRange
  audience: Audience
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
  retention_views: number
  views_timeseries: SeriesPoint[]
  watch_timeseries: SeriesPoint[]
  rating_distribution: number[]
}

// ---- request payloads -------------------------------------------------------

export interface CreateVideoPayload {
  title_ru: string
  title_en?: string | null
  description_ru?: string | null
  description_en?: string | null
  sport: Sport
  skill_level: SkillLevel
  tags: string[]
  points: number
  is_free: boolean
}

export type UpdateVideoPayload = Partial<CreateVideoPayload>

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

export interface UpdateProfilePayload {
  name_ru?: string
  name_en?: string | null
  bio_ru?: string | null
  bio_en?: string | null
  avatar_url?: string | null
  accent_color?: string
  sport?: Sport
}

export type AnalyticsRange = '7d' | '28d' | '90d' | 'all'
