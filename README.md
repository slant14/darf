# DARF Instructor Portal

A standalone, integration-ready portal that lets **DARF** coaches upload
instructional video lessons and see watch-based analytics for how those lessons
perform in the DARF mobile app.

- **Backend** — Go (chi, pgx, JWT, S3/MinIO, ffmpeg) — `backend/`
- **Frontend** — Vite + React + TypeScript + Tailwind + shadcn/ui — `frontend/`
- **Infra** — PostgreSQL + MinIO + Docker Compose

DARF is Russian-first and bilingual (RU canonical, EN optional) and has exactly
two disciplines: **Soccer (Футбол)** and **Boxing (Бокс)**. The full product
brief lives in [`docs/SPEC.md`](docs/SPEC.md); the mobile-facing API contract is
documented in [`docs/MOBILE_API.md`](docs/MOBILE_API.md).

---

## Quickstart (5 minutes)

You only need **Docker** (Compose v2). Go, Node, and ffmpeg all run in
containers.

```bash
cp .env.example .env        # optional for local host runs; compose sets its own
make up                     # build + start postgres, minio, backend, frontend
make seed                   # accounts + 21 videos + ~90 days of analytics
```

`make migrate` exists too, but the API applies migrations on boot, so `make up`
already leaves the schema current.

Then open:

| What | URL |
|---|---|
| Portal | http://localhost:5173 |
| API | http://localhost:8080/api/v1 (health: `/healthz`) |
| MinIO console | http://localhost:9001 (`minioadmin` / `minioadmin`) |

### Seed credentials

Every seeded account shares one development password, printed at the end of
`make seed`:

```
password: darf-dev-2026
```

| Email | Role |
|---|---|
| `admin@darf.app` | admin |
| `rich@darf.app`, `ricky@darf.app` | instructor (boxing) |
| `pano@darf.app`, `marco@darf.app` | instructor (soccer) |
| `newcoach@darf.app` | instructor, **pending approval** |

Set `SEED_PASSWORD` to override it. Sign in as `admin@darf.app` to see the
moderation queues; `newcoach@darf.app` demonstrates the gated pending state.

---

## Repository layout

```
backend/        Go API
  cmd/api       server entrypoint (also applies migrations on boot)
  cmd/seed      demo dataset generator
  internal/     domain, auth, videos, analytics, media, app (mobile contract)
  migrations/   plain SQL, applied in filename order
frontend/       React portal (Vite)
  src/lib       API client, design tokens, formatters, theme
  src/pages     auth, dashboard, videos, upload, deep-dive, audience, admin
  src/components  UI primitives, charts, badges, layout
docs/SPEC.md       the product brief (source of truth)
docs/MOBILE_API.md the mobile contract for the Flutter app
docker-compose.yml
Makefile        make up | migrate | seed | test | reset | logs
```

## Make targets

Run `make help` for the full list. Highlights: `make up`, `make seed`,
`make test` (backend unit tests + portal typecheck), `make reset` (wipe
volumes), `make logs`.

---

## The portal

Access token in memory, refresh in an httpOnly `SameSite=Strict` cookie, silent
refresh on boot and on any 401. Routes are role- and status-guarded to mirror
the API's middleware, so a `pending` coach sees the waiting-room screen rather
than a wall of 403s.

| Screen | What it does |
|---|---|
| Dashboard | KPI tiles with previous-window deltas, metric/interval time series, discipline + level splits, top videos |
| My videos | Filter by status/discipline/level, search, publish, archive, delete |
| Upload | Three steps — details create the draft, the file goes straight to storage via a presigned PUT, then publish |
| Video deep-dive | Retention curve, views vs watch time, rating distribution, twelve KPIs |
| Audience | Discipline, level, platform, language and country breakdowns |
| Profile | Public name, bilingual bio, accent colour, password change |
| Admin | Approve/suspend/verify coaches, assign roles, moderate videos, platform-wide analytics scoped to any coach |

Russian is the default language with an EN toggle; light and dark themes both
ship. Soccer is blue (`#1877E0`) and boxing is red (`#B71C1C`) in every chart,
badge and chip.

---

## Recorded deviations from the brief

The brief marks its stack choices **SHOULD**; the following are adjusted for
this environment and noted here as required.

1. **Migrations** use a small embedded SQL runner (`internal/store/migrate.go` +
   `migrations/*.sql`, applied in filename order and tracked in
   `schema_migrations`) instead of the golang-migrate/goose **CLI**. Rationale:
   avoids a host CLI dependency; migrations run automatically on API boot and via
   `make migrate`. The SQL files remain plain, reviewable, and CLI-compatible.
2. **Database access** uses hand-written, parameterised **pgx** queries instead
   of **sqlc**-generated code. Rationale: the sqlc binary is not available in the
   build environment; hand-written pgx keeps queries type-checked and
   dependency-free. The schema and query style stay sqlc-compatible so it can be
   introduced later.
3. **shadcn/ui components are vendored by hand** (`frontend/src/components/ui/`)
   rather than pulled with the `shadcn` CLI, which needs a host Node toolchain.
   shadcn is a copy-paste component collection by design, so these are the same
   Radix + `class-variance-authority` + Tailwind primitives, written in place and
   trimmed to what the portal actually uses.
4. **Bucket setup happens in the API, not a sidecar container.** The compose
   file originally used a one-shot `minio/mc` container to create the bucket and
   set its public-read policy. That is now `media.Storage.EnsureBucket`, called
   on API boot — one fewer image to pull and one fewer service to keep in sync.
5. **The seeder ingests in-process rather than over HTTP.** The brief suggests
   seeding "through `POST /app/events` where possible". `cmd/seed` instead calls
   the same `analytics` repository functions that endpoint calls, in the same
   per-viewer batch envelopes, then rebuilds the rollups with the same
   `RecomputeDay` logic. The numbers are still produced by production code; this
   only avoids ~191k HTTP round-trips, keeping a full seed under a minute.

---

## Tests

`make test` runs both suites in disposable containers:

- **Backend** — unit tests over the parts where a bug would be silent: the daily
  rollup maths (`ComputeDailyStats`, including retention monotonicity and the
  zero-duration and clamping edge cases), analytics window/interval parsing, JWT
  issue/parse separation between access and refresh tokens, bcrypt round-trips,
  opaque cursor encoding, and the closed domain enums and tag vocabulary.
- **Frontend** — a strict `tsc --noEmit` pass over the whole app, which is what
  catches drift between the React code and the API response types in
  `src/types/api.ts`.

---

## Environment variables

See [`.env.example`](.env.example) for the full, documented set (app, database,
auth/JWT, CORS, S3/MinIO, media, mobile app key, upload limits). The portal
build takes a single `VITE_API_URL`, passed by compose.
# darf
