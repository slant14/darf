# DARF Club Platform

A standalone, integration-ready portal that lets **football clubs** manage the
students who train in the DARF mobile app: hand out QR activation codes, publish
their own trainings, commission new ones from DARF, and see who is actually
training.

- **Backend** — Go (chi, pgx, JWT, S3/MinIO, ffmpeg) — `backend/`
- **Frontend** — Vite + React + TypeScript + Tailwind + shadcn/ui — `frontend/`
- **Infra** — PostgreSQL + MinIO + Docker Compose

DARF is Russian-first and bilingual (RU canonical, EN optional). The product is
football-only. The mobile-facing API contract is documented in
[`docs/MOBILE_API.md`](docs/MOBILE_API.md); the original instructor-portal brief
is kept for history in [`docs/SPEC.md`](docs/SPEC.md) — see
[The club pivot](#the-club-pivot) for what changed.

---

## Quickstart (5 minutes)

You only need **Docker** (Compose v2). Go, Node, and ffmpeg all run in
containers.

```bash
cp .env.example .env        # optional for local host runs; compose sets its own
make up                     # build + start postgres, minio, backend, frontend
make seed                   # staff, 3 clubs, rosters, codes, library, ~90 days of training
```

`make migrate` exists too, but the API applies migrations on boot, so `make up`
already leaves the schema current.

Then open:

| What | URL |
|---|---|
| Portal | http://localhost:5173 |
| API | http://localhost:8080/api/v1 (health: `/healthz`) |
| MinIO console | http://localhost:9001 (`minioadmin` / `minioadmin`) |

> Postgres publishes on host port **15432**, not 5432, so it does not clash with
> another local instance. Inside the compose network it is still `postgres:5432`.

### Seed credentials

Every seeded account shares one development password, printed at the end of
`make seed`:

```
password: darf-dev-2026
```

| Email | Role |
|---|---|
| `admin@darf.app` | DARF staff |
| `owner@severnaya.club` | owner · ФК Северная Звезда (yearly plan) |
| `staff@severnaya.club` | staff · ФК Северная Звезда |
| `owner@granit.club` | owner · ФК Гранит (monthly plan, nearly out of codes) |
| `owner@vostok.club` | owner · ФК Восток, **awaiting approval** |

Set `SEED_PASSWORD` to override it. Sign in as `admin@darf.app` to see the
moderation queues and the platform view; `owner@vostok.club` demonstrates the
gated pending state.

---

## Repository layout

```
backend/        Go API
  cmd/api       server entrypoint (also applies migrations on boot)
  cmd/seed      demo dataset generator
  internal/     domain, auth, clubs, students, codes, billing, qrcode,
                videos, training, analytics, media, app (mobile contract)
  migrations/   plain SQL, applied in filename order
frontend/       React portal (Vite)
  src/lib       API client, design tokens, formatters, theme
  src/pages     auth, dashboard, students, QR codes, videos, trainers,
                training requests, mailbox, club settings, admin
  src/components  UI primitives, charts, badges, QR rendering, layout
docs/SPEC.md       the original instructor-portal brief (historical)
docs/MOBILE_API.md the mobile contract for the Flutter app
docker-compose.yml
Makefile        make up | migrate | seed | test | reset | logs
```

## Make targets

Run `make help` for the full list. Highlights: `make up`, `make seed`,
`make test` (backend unit tests + portal typecheck), `make reset` (wipe
volumes), `make logs`.

---

## How the product works

A club buys a subscription. Its students never sign up: the club adds them to
its roster, the portal issues each one a **QR activation code**, and scanning it
in the DARF app binds that code to that phone. From then on every training the
student completes flows back as analytics attributed to the club.

**Activation codes are the unit of business.** A plan includes a quota of codes
per period (monthly: 15/month, yearly: 100/year); beyond that a club orders more
at \$5.00 (monthly) or \$4.00 (yearly) each, with volume discounts of 5/10/20/25%
at 10/25/40/100 codes. Issuing a code spends one credit; revoking and reissuing
(lost phone, new device) spends another, which is why the ledger exists.
`internal/billing` is pure arithmetic with no I/O, so the price a club is quoted
and the price it is charged come from the same tested code.

**Content comes from two places.** The DARF library is published by staff and
visible to every club; a club's own trainings are visible only to its students.
The mobile feed merges both and labels each card `general` or `club`. A club
that wants a training it cannot film itself files a **training request** — a
brief plus a reference video — which DARF staff review, price by complexity, and
deliver; the thread lives in the club's mailbox.

---

## The portal

Access token in memory, refresh in an httpOnly `SameSite=Strict` cookie, silent
refresh on boot and on any 401. Routes are role- and status-guarded to mirror
the API's middleware, so a club awaiting approval sees the waiting-room screen
rather than a wall of 403s.

| Screen | What it does |
|---|---|
| Dashboard | KPI tiles with previous-window deltas, metric/interval time series, level/squad/source splits, code balance, leaderboard preview, top trainings |
| Students | Roster with search and squad/level/status filters, add students, issue and show QR codes, per-student detail with their own training history |
| Leaderboard | Club ranking by points, practices or watch time over any window |
| QR codes | Every issued code and its state, revoke and reissue, credit balance, price calculator and orders |
| Videos | The club's own trainings — filter by status/level, search, publish, archive, delete |
| Upload | Three steps — details create the draft, the file goes straight to storage via a presigned PUT, then publish |
| Video deep-dive | Retention curve, starts vs watch time, rating distribution, per-training KPIs |
| Trainers | The club's coaching staff, who trainings and requests are attributed to |
| Training requests | File a brief with a reference video, track review → quote → accept/decline → delivery |
| Mailbox | The thread with DARF staff, unread badge in the sidebar |
| Club | Name, city, kit colours (preset palette or hand-picked), crest, plan |
| Profile | Own name, email, password change |
| Admin | Approve/suspend clubs, moderate the DARF library, review and price training requests, mark QR orders paid, platform-wide analytics |

Russian is the default language with an EN toggle; light and dark themes both
ship. Each club's kit colours theme its own portal, so the accent in every
chart, badge and chip is the club's own.

---

## The club pivot

The build began as an *instructor* portal — individual coaches, two disciplines
(soccer and boxing), a social feed with likes, shares and follows. That brief is
`docs/SPEC.md`, kept verbatim for history.

The product then changed shape: the customer is a football club, not a coach.
`backend/migrations/0008_club_platform.sql` is the record of that change and is
a clean slate rather than a back-fill — the instructor-era tables held only
seeded demo data, so they are dropped. Concretely:

- instructors → **clubs** with `owner`/`staff` users, plus DARF `admin` staff;
- boxing is gone, football only; the sport dimension went with it;
- **students, activation codes, credits and orders** are new, and are the
  commercial core of the product;
- **training requests** and the **mailbox** are new;
- the event vocabulary shrank from nine types to four (`view_start`,
  `progress`, `view_complete`, `rating`) — impressions, likes, shares and
  follows were social-feed metrics with no meaning for a club asking whether its
  students trained;
- analytics are now per (student, video, day) as well as per (video, club, day),
  which is what makes "how many different trainings did this student do" exact
  over any window, and what the leaderboard's points are summed from.

Run `make reset && make up && make seed` for a fresh database on the new schema.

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
5. **QR symbols are generated in-repo** (`internal/qrcode`), a hand-written
   ISO/IEC 18004 byte-mode encoder at EC level M for versions 1–10. Rationale:
   the API keeps building in network-restricted environments, and an activation
   URL fits version 10 many times over.
6. **The seeder ingests in-process rather than over HTTP.** `cmd/seed` calls the
   same `analytics` repository functions `POST /app/events` calls, in the same
   batch envelopes, then rebuilds the rollups with the same recompute logic. The
   numbers are still produced by production code; this only avoids thousands of
   HTTP round-trips, keeping a full seed under ten seconds.

---

## Tests

`make test` runs both suites in disposable containers:

- **Backend** — unit tests over the parts where a bug would be silent: the daily
  rollup maths (`ComputeDailyStats`, including retention monotonicity and the
  zero-duration and clamping edge cases), analytics window/interval parsing, the
  billing quota/discount arithmetic, the QR encoder against the standard's own format/version codewords and a
  read-back of the interleaved data out of the finished symbol,
  JWT issue/parse separation between access and refresh tokens, bcrypt
  round-trips, opaque cursor encoding, and the closed domain enums.
- **Frontend** — a strict `tsc --noEmit` pass over the whole app, which is what
  catches drift between the React code and the API response types in
  `src/types/api.ts`.

---

## Environment variables

See [`.env.example`](.env.example) for the full, documented set (app, database,
auth/JWT, CORS, S3/MinIO, media, mobile app key, upload limits). The portal
build takes a single `VITE_API_URL`, passed by compose.
