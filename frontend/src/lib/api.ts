import type {
  AccountStatus,
  ActivationCode,
  AdminClub,
  AdminOverviewResponse,
  AuthResponse,
  BreakdownsResponse,
  Club,
  CodeStatus,
  CodeWithQR,
  CreateRequestPayload,
  CreateStudentPayload,
  CreateVideoPayload,
  Credits,
  LeaderboardResponse,
  Message,
  Order,
  OrderStatus,
  OverviewResponse,
  Page,
  Pricing,
  Quote,
  RequestStatus,
  SignupPayload,
  SkillLevel,
  Student,
  StudentAnalyticsResponse,
  StudentFilters,
  StudentStatus,
  ThumbnailURLResponse,
  TimeseriesResponse,
  TopVideosResponse,
  Trainer,
  TrainersResponse,
  TrainingRequest,
  UpdateClubPayload,
  UpdateStudentPayload,
  UpdateVideoPayload,
  UploadURLResponse,
  User,
  Video,
  VideoAnalyticsResponse,
  VideoStatus,
} from '@/types/api'

export type { SignupPayload }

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
    me: () => request<User>('/auth/me'),
  },

  profile: {
    get: () => request<User>('/me/profile'),
    update: (payload: { name?: string }) =>
      request<User>('/me/profile', { method: 'PATCH', body: payload }),
    changePassword: (current_password: string, new_password: string) =>
      request<{ status: string }>('/me/password', {
        method: 'POST',
        body: { current_password, new_password },
      }),
  },

  club: {
    get: () => request<Club>('/club'),
    update: (payload: UpdateClubPayload) =>
      request<Club>('/club', { method: 'PATCH', body: payload }),
    users: () => request<Page<User>>('/club/users'),
  },

  trainers: {
    list: () => request<Page<Trainer>>('/trainers'),
    create: (payload: { name: string; title?: string | null; avatar_url?: string | null }) =>
      request<Trainer>('/trainers', { method: 'POST', body: payload }),
    update: (id: string, payload: { name?: string; title?: string | null; avatar_url?: string | null }) =>
      request<Trainer>(`/trainers/${id}`, { method: 'PATCH', body: payload }),
    remove: (id: string) => request<void>(`/trainers/${id}`, { method: 'DELETE' }),
  },

  students: {
    list: (params: {
      status?: StudentStatus | ''
      squad?: string
      search?: string
      cursor?: string
      limit?: number
    }) => request<Page<Student>>(`/students${qs(params)}`),
    filters: () => request<StudentFilters>('/students/filters'),
    get: (id: string) => request<Student>(`/students/${id}`),
    create: (payload: CreateStudentPayload) =>
      request<Student>('/students', { method: 'POST', body: payload }),
    update: (id: string, payload: UpdateStudentPayload) =>
      request<Student>(`/students/${id}`, { method: 'PATCH', body: payload }),
    remove: (id: string) => request<void>(`/students/${id}`, { method: 'DELETE' }),
    /** The student's live code, with the QR matrix ready to render or print. */
    qr: (id: string) => request<CodeWithQR>(`/students/${id}/qr`),
    issueQR: (id: string, reason: 'initial' | 'device_change' | 'lost' | 'other') =>
      request<CodeWithQR>(`/students/${id}/qr`, { method: 'POST', body: { reason } }),
  },

  codes: {
    list: (params: {
      status?: CodeStatus | ''
      student_id?: string
      search?: string
      cursor?: string
      limit?: number
    }) => request<Page<ActivationCode>>(`/qr-codes${qs(params)}`),
    revoke: (id: string) =>
      request<ActivationCode>(`/qr-codes/${id}/revoke`, { method: 'POST' }),
    credits: () => request<Credits>('/qr-credits'),
    pricing: () => request<Pricing>('/qr-pricing'),
    quote: (quantity: number) => request<Quote>(`/qr-orders/quote${qs({ quantity })}`),
    orders: (params: { status?: OrderStatus | ''; cursor?: string }) =>
      request<Page<Order>>(`/qr-orders${qs(params)}`),
    order: (quantity: number) =>
      request<Order>('/qr-orders', { method: 'POST', body: { quantity } }),
    pay: (id: string) => request<Order>(`/qr-orders/${id}/pay`, { method: 'POST' }),
    cancelOrder: (id: string) => request<Order>(`/qr-orders/${id}/cancel`, { method: 'POST' }),
  },

  videos: {
    listMine: (params: {
      status?: VideoStatus | ''
      level?: SkillLevel | ''
      trainer_id?: string
      include_general?: boolean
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

  requests: {
    list: (params: { status?: RequestStatus | ''; cursor?: string }) =>
      request<Page<TrainingRequest>>(`/training-requests${qs(params)}`),
    get: (id: string) => request<TrainingRequest>(`/training-requests/${id}`),
    create: (payload: CreateRequestPayload) =>
      request<TrainingRequest>('/training-requests', { method: 'POST', body: payload }),
    update: (id: string, payload: Partial<CreateRequestPayload>) =>
      request<TrainingRequest>(`/training-requests/${id}`, { method: 'PATCH', body: payload }),
    remove: (id: string) => request<void>(`/training-requests/${id}`, { method: 'DELETE' }),
    uploadURL: (id: string, content_type: string) =>
      request<UploadURLResponse>(`/training-requests/${id}/upload-url`, {
        method: 'POST',
        body: { content_type },
      }),
    complete: (id: string) =>
      request<TrainingRequest>(`/training-requests/${id}/complete`, { method: 'POST' }),
    submit: (id: string) =>
      request<TrainingRequest>(`/training-requests/${id}/submit`, { method: 'POST' }),
    accept: (id: string) =>
      request<TrainingRequest>(`/training-requests/${id}/accept`, { method: 'POST' }),
    decline: (id: string) =>
      request<TrainingRequest>(`/training-requests/${id}/decline`, { method: 'POST' }),
  },

  messages: {
    list: (params: { unread?: boolean; request_id?: string; cursor?: string; limit?: number }) =>
      request<Page<Message>>(`/messages${qs(params)}`),
    unreadCount: () => request<{ unread: number }>('/messages/unread-count'),
    markRead: (id: string) => request<Message>(`/messages/${id}/read`, { method: 'POST' }),
    reply: (payload: { request_id?: string | null; subject: string; body: string }) =>
      request<Message>('/messages', { method: 'POST', body: payload }),
  },

  analytics: {
    overview: (params: { range?: string; club_id?: string }) =>
      request<OverviewResponse>(`/analytics/overview${qs(params)}`),
    timeseries: (params: { range?: string; metric?: string; interval?: string; club_id?: string }) =>
      request<TimeseriesResponse>(`/analytics/timeseries${qs(params)}`),
    leaderboard: (params: {
      range?: string
      sort?: string
      search?: string
      include_inactive?: boolean
      limit?: number
    }) => request<LeaderboardResponse>(`/analytics/leaderboard${qs(params)}`),
    topVideos: (params: { range?: string; sort?: string; limit?: number }) =>
      request<TopVideosResponse>(`/analytics/top-videos${qs(params)}`),
    trainers: (params: { range?: string }) =>
      request<TrainersResponse>(`/analytics/trainers${qs(params)}`),
    breakdowns: (params: { range?: string }) =>
      request<BreakdownsResponse>(`/analytics/breakdowns${qs(params)}`),
    student: (id: string, params: { range?: string; interval?: string }) =>
      request<StudentAnalyticsResponse>(`/analytics/students/${id}${qs(params)}`),
    video: (id: string, params: { range?: string; interval?: string }) =>
      request<VideoAnalyticsResponse>(`/analytics/videos/${id}${qs(params)}`),
  },

  admin: {
    clubs: (params: { status?: AccountStatus | ''; cursor?: string }) =>
      request<Page<AdminClub>>(`/admin/clubs${qs(params)}`),
    approveClub: (id: string) => request<Club>(`/admin/clubs/${id}/approve`, { method: 'POST' }),
    suspendClub: (id: string) => request<Club>(`/admin/clubs/${id}/suspend`, { method: 'POST' }),
    updateClub: (id: string, payload: UpdateClubPayload) =>
      request<Club>(`/admin/clubs/${id}`, { method: 'PATCH', body: payload }),
    messageClub: (id: string, payload: { subject: string; body: string }) =>
      request<Message>(`/admin/clubs/${id}/messages`, { method: 'POST', body: payload }),

    videos: (params: {
      club_id?: string
      general?: boolean
      status?: VideoStatus | ''
      search?: string
      cursor?: string
    }) => request<Page<Video>>(`/admin/videos${qs(params)}`),
    createLibraryVideo: (payload: CreateVideoPayload) =>
      request<Video>('/admin/videos', { method: 'POST', body: { ...payload, general: true } }),
    moderate: (id: string, decision: 'approve' | 'reject', reason?: string) =>
      request<Video>(`/admin/videos/${id}/moderate`, {
        method: 'POST',
        body: { decision, reason: reason ?? '' },
      }),

    requests: (params: { status?: RequestStatus | ''; open?: boolean; cursor?: string }) =>
      request<Page<TrainingRequest>>(`/admin/training-requests${qs(params)}`),
    request: (id: string) => request<TrainingRequest>(`/admin/training-requests/${id}`),
    startReview: (id: string) =>
      request<TrainingRequest>(`/admin/training-requests/${id}/review`, { method: 'POST' }),
    quote: (id: string, payload: { complexity: string; price_cents: number; notes?: string }) =>
      request<TrainingRequest>(`/admin/training-requests/${id}/quote`, {
        method: 'POST',
        body: payload,
      }),
    deliver: (id: string) =>
      request<TrainingRequest>(`/admin/training-requests/${id}/deliver`, { method: 'POST' }),

    orders: (params: { club_id?: string; status?: OrderStatus | ''; cursor?: string }) =>
      request<Page<Order>>(`/admin/qr-orders${qs(params)}`),
    payOrder: (id: string) => request<Order>(`/admin/qr-orders/${id}/pay`, { method: 'POST' }),

    overview: (params: { range?: string; club_id?: string }) =>
      request<AdminOverviewResponse>(`/admin/analytics/overview${qs(params)}`),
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
