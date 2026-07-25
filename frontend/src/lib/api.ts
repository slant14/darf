import type {
  AuthResponse,
  Instructor,
  Page,
  Video,
  CreateVideoPayload,
  UpdateVideoPayload,
  UploadURLResponse,
  ThumbnailURLResponse,
  UpdateProfilePayload,
  OverviewResponse,
  TimeseriesResponse,
  TopVideosResponse,
  AudienceResponse,
  VideoAnalyticsResponse,
  Sport,
  VideoStatus,
  SkillLevel,
  AccountStatus,
  Role,
} from '@/types/api'

export const API_URL: string =
  (import.meta.env.VITE_API_URL as string | undefined) ?? 'http://localhost:8080/api/v1'

/** Error carrying the server's `{error:{code,message,details}}` envelope. */
export class ApiError extends Error {
  readonly status: number
  readonly code: string
  readonly details?: Record<string, unknown>

  constructor(status: number, code: string, message: string, details?: Record<string, unknown>) {
    super(message)
    this.name = 'ApiError'
    this.status = status
    this.code = code
    this.details = details
  }
}

// ---- access token (in memory only, per spec §7) ------------------------------

let accessToken: string | null = null
let onAuthLost: (() => void) | null = null

export function setAccessToken(token: string | null) {
  accessToken = token
}

export function getAccessToken(): string | null {
  return accessToken
}

/** Registered by AuthProvider so a failed refresh can clear app state. */
export function setAuthLostHandler(fn: (() => void) | null) {
  onAuthLost = fn
}

// A single in-flight refresh is shared by every 401 that races it, so a burst of
// parallel queries triggers one POST /auth/refresh rather than N.
let refreshInFlight: Promise<string | null> | null = null

async function refreshAccessToken(): Promise<string | null> {
  if (!refreshInFlight) {
    refreshInFlight = (async () => {
      try {
        const res = await fetch(`${API_URL}/auth/refresh`, {
          method: 'POST',
          credentials: 'include',
        })
        if (!res.ok) return null
        const body = (await res.json()) as AuthResponse
        accessToken = body.access_token
        return body.access_token
      } catch {
        return null
      } finally {
        // Cleared on the next tick so concurrent callers observe this result.
        setTimeout(() => {
          refreshInFlight = null
        }, 0)
      }
    })()
  }
  return refreshInFlight
}

interface RequestOptions {
  method?: string
  body?: unknown
  /** Skip the silent-refresh retry (used by the auth endpoints themselves). */
  noRetry?: boolean
  signal?: AbortSignal
}

async function parseError(res: Response): Promise<ApiError> {
  let code = 'unknown'
  let message = res.statusText || 'Request failed'
  let details: Record<string, unknown> | undefined
  try {
    const body = await res.json()
    if (body?.error) {
      code = body.error.code ?? code
      message = body.error.message ?? message
      details = body.error.details
    }
  } catch {
    /* non-JSON error body — keep the status text */
  }
  return new ApiError(res.status, code, message, details)
}

async function rawRequest<T>(path: string, opts: RequestOptions = {}): Promise<T> {
  const headers: Record<string, string> = {}
  if (opts.body !== undefined) headers['Content-Type'] = 'application/json'
  if (accessToken) headers['Authorization'] = `Bearer ${accessToken}`

  const res = await fetch(`${API_URL}${path}`, {
    method: opts.method ?? 'GET',
    headers,
    credentials: 'include',
    body: opts.body === undefined ? undefined : JSON.stringify(opts.body),
    signal: opts.signal,
  })

  if (res.status === 204) return undefined as T
  if (!res.ok) throw await parseError(res)
  if (res.status === 202 || res.headers.get('content-length') === '0') {
    const text = await res.text()
    return (text ? JSON.parse(text) : undefined) as T
  }
  return (await res.json()) as T
}

/** Authenticated request with one silent-refresh retry on 401. */
export async function request<T>(path: string, opts: RequestOptions = {}): Promise<T> {
  try {
    return await rawRequest<T>(path, opts)
  } catch (err) {
    if (!(err instanceof ApiError) || err.status !== 401 || opts.noRetry) throw err
    const token = await refreshAccessToken()
    if (!token) {
      accessToken = null
      onAuthLost?.()
      throw err
    }
    return rawRequest<T>(path, opts)
  }
}

function qs(params: Record<string, string | number | boolean | undefined | null>): string {
  const sp = new URLSearchParams()
  for (const [k, v] of Object.entries(params)) {
    if (v === undefined || v === null || v === '') continue
    sp.set(k, String(v))
  }
  const s = sp.toString()
  return s ? `?${s}` : ''
}

// ---- endpoints --------------------------------------------------------------

export interface SignupPayload {
  email: string
  password: string
  name_ru: string
  name_en?: string | null
  sport: Sport
}

export const api = {
  auth: {
    login: (email: string, password: string) =>
      request<AuthResponse>('/auth/login', {
        method: 'POST',
        body: { email, password },
        noRetry: true,
      }),
    signup: (payload: SignupPayload) =>
      request<AuthResponse>('/auth/signup', { method: 'POST', body: payload, noRetry: true }),
    /** Exchanges the httpOnly refresh cookie for a fresh access token. */
    refresh: () => refreshAccessToken(),
    logout: () => request<{ status: string }>('/auth/logout', { method: 'POST', noRetry: true }),
    me: () => request<Instructor>('/auth/me'),
  },

  profile: {
    get: () => request<Instructor>('/me/profile'),
    update: (payload: UpdateProfilePayload) =>
      request<Instructor>('/me/profile', { method: 'PATCH', body: payload }),
    changePassword: (current_password: string, new_password: string) =>
      request<{ status: string }>('/me/password', {
        method: 'POST',
        body: { current_password, new_password },
      }),
  },

  videos: {
    listMine: (params: {
      status?: VideoStatus | ''
      sport?: Sport | ''
      level?: SkillLevel | ''
      search?: string
      cursor?: string
      limit?: number
    }) => request<Page<Video>>(`/me/videos${qs(params)}`),
    get: (id: string) => request<Video>(`/videos/${id}`),
    create: (payload: CreateVideoPayload) =>
      request<Video>('/videos', { method: 'POST', body: payload }),
    update: (id: string, payload: UpdateVideoPayload) =>
      request<Video>(`/videos/${id}`, { method: 'PATCH', body: payload }),
    remove: (id: string) => request<void>(`/videos/${id}`, { method: 'DELETE' }),
    uploadURL: (id: string, content_type: string) =>
      request<UploadURLResponse>(`/videos/${id}/upload-url`, {
        method: 'POST',
        body: { content_type },
      }),
    complete: (id: string) => request<Video>(`/videos/${id}/complete`, { method: 'POST' }),
    thumbnailURL: (id: string) =>
      request<ThumbnailURLResponse>(`/videos/${id}/thumbnail-url`, { method: 'POST' }),
    publish: (id: string) => request<Video>(`/videos/${id}/publish`, { method: 'POST' }),
    archive: (id: string) => request<Video>(`/videos/${id}/archive`, { method: 'POST' }),
  },

  analytics: {
    overview: (params: { range?: string; instructor_id?: string }) =>
      request<OverviewResponse>(`/analytics/overview${qs(params)}`),
    timeseries: (params: {
      range?: string
      metric?: string
      interval?: string
      instructor_id?: string
    }) => request<TimeseriesResponse>(`/analytics/timeseries${qs(params)}`),
    topVideos: (params: { range?: string; sort?: string; limit?: number; instructor_id?: string }) =>
      request<TopVideosResponse>(`/analytics/top-videos${qs(params)}`),
    audience: (params: { range?: string; instructor_id?: string }) =>
      request<AudienceResponse>(`/analytics/audience${qs(params)}`),
    video: (id: string, params: { range?: string; interval?: string }) =>
      request<VideoAnalyticsResponse>(`/analytics/videos/${id}${qs(params)}`),
  },

  admin: {
    instructors: (params: { status?: AccountStatus | ''; role?: Role | ''; cursor?: string }) =>
      request<Page<Instructor>>(`/admin/instructors${qs(params)}`),
    approve: (id: string) =>
      request<Instructor>(`/admin/instructors/${id}/approve`, { method: 'POST' }),
    suspend: (id: string) =>
      request<Instructor>(`/admin/instructors/${id}/suspend`, { method: 'POST' }),
    updateInstructor: (
      id: string,
      payload: { verified?: boolean; role?: Role; name_ru?: string; name_en?: string | null },
    ) => request<Instructor>(`/admin/instructors/${id}`, { method: 'PATCH', body: payload }),

    videos: (params: {
      instructor_id?: string
      status?: VideoStatus | ''
      sport?: Sport | ''
      search?: string
      cursor?: string
    }) => request<Page<Video>>(`/admin/videos${qs(params)}`),
    moderate: (id: string, decision: 'approve' | 'reject', reason?: string) =>
      request<Video>(`/admin/videos/${id}/moderate`, {
        method: 'POST',
        body: { decision, reason: reason ?? '' },
      }),
    overview: (params: { range?: string }) =>
      request<OverviewResponse>(`/admin/analytics/overview${qs(params)}`),
  },
}

/**
 * Uploads a file straight to object storage with the presigned URL. Large files
 * never pass through the API (spec §5). XHR rather than fetch because only XHR
 * reports upload progress.
 */
export function uploadToStorage(
  url: string,
  method: string,
  headers: Record<string, string>,
  file: File | Blob,
  onProgress?: (pct: number) => void,
): Promise<void> {
  return new Promise((resolve, reject) => {
    const xhr = new XMLHttpRequest()
    xhr.open(method, url, true)
    for (const [k, v] of Object.entries(headers)) xhr.setRequestHeader(k, v)
    xhr.upload.onprogress = (e) => {
      if (e.lengthComputable && onProgress) onProgress(Math.round((e.loaded / e.total) * 100))
    }
    xhr.onload = () =>
      xhr.status >= 200 && xhr.status < 300
        ? resolve()
        : reject(new ApiError(xhr.status, 'upload_failed', `Storage rejected the upload (${xhr.status})`))
    xhr.onerror = () => reject(new ApiError(0, 'network_error', 'Upload failed'))
    xhr.send(file)
  })
}
