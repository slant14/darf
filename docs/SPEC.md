# DARF Instructor Portal — Specification (source of truth)

This is the verbatim build brief. All implementation decisions trace back here.
See the root `README.md` for how the build maps onto this spec and for any
recorded deviations.

## 1. Product context
DARF (Cyrillic **ДАРФ**) is an AI-camera fitness app (Flutter, iOS+Android),
Russian-first + bilingual (RU canonical, EN optional fallback). **Only two
disciplines: Soccer (Футбол) and Boxing (Бокс).** No other sports ever.
The app has no backend today; this portal is its first backend and introduces a
new content type: standalone video lessons. Analytics are watch-based.

Coaches → "instructors" (1:1):
| Name RU | EN | Discipline | Accent | Verified |
|---|---|---|---|---|
| Рич | Rich | boxing | #8E4A49 | yes |
| Рики | Ricky | boxing | #B71C1C | yes |
| Пано | Pano | soccer | #3A6EA5 | yes |
| Марко | Marco | soccer | #2E8B7F | yes |
App shows a `Тренер` prefix (e.g. `ТренерРич`); store bare name + display option.

## 2. What we build
Instructor Portal: React web app + Go API. Two roles:
- **Instructor** — signup, upload lessons, edit/publish, analytics for OWN videos.
- **Admin** — manage all instructors/videos, approve signups, verify/suspend,
  moderate videos, platform-wide analytics.
Standalone + integration-ready: runs/seeds/demos on its own AND ships the
mobile-facing API contract (§6). Do NOT wire the Flutter app.

## 3. Domain vocabulary
- **Disciplines**: `soccer`/`boxing` → Футбол/Бокс, Football/Boxing. Soccer=blue
  family, Boxing=red/maroon family (consistent in every chart/badge).
- **Skill levels** (1–5): novice Новичок, beginner Начинающий, intermediate
  Средний, advanced Продвинутый, expert Эксперт.
  Gradients: 1 #3A6EA5→#1B3A57, 2 #7E57C2→#4527A0, 3 #2E8B7F→#155249,
  4 #E08A00→#8A5300, 5 #C2185B→#7A0E39.
- **Tags** (RU→EN): Руки→Hands, Корпус→Body, Атака→Attack, Разминка→Warm-up,
  Боксёрский мешок→Heavy bag, Защита→Defense, Пас→Passing, Слабая нога→Weak foot,
  Кардио→Cardio, Работа ног→Footwork, Выносливость→Endurance,
  Медленный темп→Slow tempo, Быстрый темп→Fast tempo, До 10 минут→Under 10 min.
- **Points**: videos carry `points` (120–430); app DU level = 1 + floor(total/1000).
  Portal analytics are watch-based, not points-based.
- **Premium gating**: `is_free` flag on videos.

## 4. Data model (Postgres, uuid pks, created_at/updated_at UTC, bilingual *_ru/*_en)
- `instructors`: id, email(citext unique), password_hash(bcrypt≥12), name_ru,
  name_en?, sport enum, bio_ru?, bio_en?, avatar_url?, accent_color, verified,
  role(instructor|admin), status(pending|active|suspended default pending).
- `videos`: id, instructor_id, title_ru/en, description_ru/en, sport, skill_level,
  tags text[], duration_seconds, points, is_free, storage_key, playback_url?,
  hls_url?, thumbnail_url?, status(draft|uploading|processing|ready|published|
  archived|rejected), rejection_reason?, published_at?.
- `analytics_events` (append-only): id, video_id, app_user_id, type(impression|
  view_start|progress|view_complete|like|unlike|follow|share|rating),
  position_seconds?, watch_seconds?, value?, session_id?, platform?, language?,
  country?, occurred_at, received_at, client_event_id? (dedupe).
- `daily_video_stats`: (video_id,date) pk, impressions, views(view_start),
  unique_viewers(distinct app_user_id), completes, total_watch_seconds,
  likes, shares, follows_gained, ratings_count, ratings_sum,
  retention_buckets int[10].

## 5. Go backend
Stack: Go 1.22+, chi router, pgx v5 pool, JWT (golang-jwt v5), bcrypt, S3 via
aws-sdk-go-v2 (MinIO local), ffmpeg/ffprobe for probe+thumbnail. Base `/api/v1`,
snake_case JSON, error envelope `{error:{code,message,details}}`, Bearer access
(~15m) + httpOnly Secure SameSite=Strict refresh cookie (~7d). RBAC: RequireAuth,
RequireRole("admin"), ownership checks. Cursor pagination (limit 20, max 100).
Endpoints: see §5.4 of the brief (auth, me/videos, analytics, admin).
Upload flow: create draft → presigned PUT → complete → processing (ffprobe +
thumbnail) → ready → publish. Large files never stream through the API.

## 6. Mobile contract (build + document, do NOT wire app)
Auth via `X-DARF-App-Key` header.
- `GET /api/v1/app/content?sport=&level=&cursor=&limit=` → published cards.
- `GET /api/v1/app/instructors/{id}`.
- `POST /api/v1/app/events` → batch ingest (offline buffered, dedupe on
  client_event_id), feeds daily rollup.

## 7. React portal
Vite+React+TS, React Router, TanStack Query, react-hook-form+zod, Tailwind +
shadcn/ui + Radix, Recharts, react-i18next (RU default, EN toggle). Access token
in memory, refresh cookie, silent refresh, role-protected routes. Light/dark.
Design tokens: brand green #22E06B (gradient #2BF07C→#10B457), dark surfaces
(#0A0B0D/#141619/#1D2024/#2A2E33), DuLight palette. Radius 16px cards / 12px chips.
Soccer=blue, Boxing=red — everywhere. Screens: Auth, Dashboard, Videos, Upload,
Video deep-dive (retention curve), Audience, Profile, Admin.

## 8. Analytics (watch-based, from daily_video_stats — never scan raw for reads)
Impressions, Views(view_start), Unique viewers, Watch time, Avg watch time,
Completion rate(completes/views), Avg watch %, Retention curve(buckets/views),
Engagement(likes/shares/ratings avg+dist, follows), CTR(views/impressions).
Dimensions: sport, skill_level, platform, language, country, time.
Default range 28d; each KPI shows delta vs previous equal window.
Chart colors: soccer #1877E0, boxing #B71C1C. Format big numbers (12.4K, 3.1h).

## 9. Seed
Admin `admin@darf.app` + 4 instructors (active, verified) + 1 pending, dev
passwords printed. ~21 videos (see brief table) all published, published_at
spread over ~120 days. ~90 days realistic analytics: trending daily views,
weekend seasonality, free/novice higher, monotonic retention (100%→35–55%),
completion 30–70%, rating 3.8–4.9, ios~60/android~40, ru~80/en~20, countries
RU/KZ/BY/UA + tail. Seed through POST /app/events where possible.

## 10–13. NFR / deliverables / out-of-scope / locked decisions
See the full brief. Key: docker-compose (postgres+minio+backend+frontend),
Makefile (up/migrate/seed/test), README quickstart + seed creds. Out of scope:
wiring Flutter, real payments, camera/vision, push, ABR HLS (single MP4 ok).
Locked: standalone but integration-ready; two roles; instructor signup gated by
admin approval.
