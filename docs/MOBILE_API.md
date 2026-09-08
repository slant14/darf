# DARF mobile contract

The API surface the **DARF Flutter app** consumes. It is built and documented
here but deliberately **not wired into the app**.

Everything lives under `/api/v1/app` and is separate from the club portal's own
endpoints: no JWT, no cookies, no club-ownership rules. A student never signs
up and never has a password — they scan the QR code their club printed, and the
device is bound to that code from then on.

- **Base URL** — `http://localhost:8080/api/v1` in development
- **Auth** — every request sends `X-DARF-App-Key: <key>`, configured as
  `APP_API_KEY` on the server (compose default: `darf-dev-app-key`). A missing
  or wrong key is `401 unauthorized`. The comparison is constant-time.
- **Identity** — `POST /app/activate` returns an `app_user_id`; the app stores
  it and passes it back on every later call (query string on reads, body field
  on `POST /app/events`).
- **Encoding** — JSON, snake_case, UTF-8. Russian text is canonical.
- **Errors** — the same envelope as the rest of the API:

```json
{ "error": { "code": "conflict", "message": "…", "details": { "reason": "device_mismatch" } } }
```

| Code | HTTP | Meaning |
|---|---|---|
| `unauthorized` | 401 | missing or wrong app key |
| `validation_error` | 422 | a field failed validation |
| `bad_request` | 400 | malformed body or cursor |
| `not_found` | 404 | unknown code, or a device that has not activated |
| `conflict` | 409 | the code cannot be used on this device (see `details.reason`) |
| `rate_limited` | 429 | too many requests (not currently emitted on `/app`; the limiter guards portal auth only) |
| `internal_error` | 500 | unexpected server failure |

### Bilingual fields

App-facing bilingual fields are **always both populated**: when a club has not
supplied an English string, `en` falls back to the Russian text rather than
being `null`. The app can render `en` directly without a fallback branch.

```json
"title": { "ru": "Пас внутренней стороной стопы", "en": "Inside-foot passing" }
```

---

## `POST /app/activate`

Exchanges a scanned QR code for the student's app identity. This is the app's
only sign-in: there is no email, password or account creation.

| Field | Type | Notes |
|---|---|---|
| `code` | string | **required**, the scanned code, e.g. `ERR9-HSSM-6GN9` |
| `device_id` | string | **required**, stable per install |

Codes are upper-cased and trimmed server-side, so a hand-typed `err9-hssm-6gn9`
works as well as a scan.

```bash
curl -X POST "$BASE/app/activate" \
     -H "X-DARF-App-Key: $APP_KEY" -H 'Content-Type: application/json' \
     -d '{ "code": "ERR9-HSSM-6GN9", "device_id": "a3f1…" }'
```

```json
{
  "app_user_id": "09c0a87c-88d1-4546-899a-19bdaaaad39f",
  "student": { "id": "09c0a87c-…", "name": "Софья Белова", "squad": "U13" },
  "club": {
    "id": "41e28897-…",
    "name": "ФК Северная Звезда",
    "primary_color": "#1877E0",
    "secondary_color": "#0B1F3A",
    "logo_url": null
  }
}
```

The `club` block is what the app themes itself with: a student sees their own
club's colours and crest inside DARF.

**A code binds to exactly one device.** Activating again from the *same*
`device_id` is idempotent and returns the same identity, so the app may replay
it safely after a reinstall of the same handset. From a different device it is
`409 conflict`:

| `details.reason` | When |
|---|---|
| `device_mismatch` | the code is already active on another device |
| `code_retired` | the code was revoked or replaced by the club |

Both mean the same thing to the student: **ask your club for a new code.** The
club issues a replacement from the portal (Students → QR, or the QR codes page),
which retires the old one.

> **Revocation is not enforced on this surface.** Retiring a code stops it being
> *scanned again*; it does not cut off the device that already scanned it. That
> device keeps a `200` on `/app/me`, keeps its club feed, and keeps having its
> events accepted. Nothing here currently re-checks the code after activation,
> so "revoke a lost phone" does not yet do what its name implies.

---

## `GET /app/me`

The student's profile for the app header.

| Query | Type | Notes |
|---|---|---|
| `app_user_id` | uuid | **required** |

```json
{ "student": { "id": "09c0a87c-…", "name": "Софья Белова", "squad": "U13" } }
```

Nothing else about the student is collected, so nothing else can be returned.
An `app_user_id` that was never activated (or whose student was deleted) is
`404 not_found` — the app should send the user back to the QR scanner.

---

## `GET /app/content`

The training feed, newest first by `published_at`. Only `published` videos are
ever returned.

| Query | Type | Notes |
|---|---|---|
| `app_user_id` | uuid | optional; see below |
| `level` | `novice` \| `beginner` \| `intermediate` \| `advanced` \| `expert` | optional filter |
| `limit` | int | default 20, max 100 |
| `cursor` | string | opaque, from `next_cursor` |

**`app_user_id` widens the feed.** Without it the response is the general DARF
library only — enough to show a preview before the student has scanned anything.
With it the student's own club's trainings are merged in, and each card says
which it is:

```json
{
  "items": [
    {
      "id": "6954d450-…",
      "title": { "ru": "Разбор позиционной атаки", "en": "Positional attack breakdown" },
      "description": { "ru": "Как команда вскрывает низкий блок соперника.", "en": "…" },
      "skill_level": "intermediate",
      "tags": ["attack", "tactics"],
      "duration_seconds": 412,
      "points": 30,
      "thumbnail_url": "http://localhost:9000/darf/thumbnails/…jpg",
      "playback_url": "http://localhost:9000/darf/videos/…mp4",
      "source": "club",
      "trainer_name": "Пано Дмитриев"
    }
  ],
  "next_cursor": "eyJ0IjoiMjAyNi0wOC0xMlQwOTo0MTowMloiLCJpZCI6IjY5NTRkNDUwIn0"
}
```

| Field | Notes |
|---|---|
| `source` | `general` — the DARF library, visible to every club; `club` — filmed by the student's own club |
| `points` | what completing this training is worth on the club leaderboard |
| `trainer_name` | set on `club` trainings that name a trainer, else `null` |

Paginate by passing `next_cursor` back as `cursor`; a `null` `next_cursor` is
the end of the feed.

---

## `POST /app/events`

The analytics sink. Everything the portal reports is derived from these events,
so this is the only write the app makes.

**Envelope.** One request carries one `app_user_id` and its events.

| Field | Type | Notes |
|---|---|---|
| `app_user_id` | uuid | **required**, from `POST /app/activate` |
| `events` | array | **required**, 1–500 items; body capped at 4 MB |

**Event.**

| Field | Type | Notes |
|---|---|---|
| `video_id` | uuid | **required** |
| `type` | `view_start` \| `progress` \| `view_complete` \| `rating` | **required** |
| `occurred_at` | RFC 3339 | **required**, when it happened *on the device* |
| `session_id` | string | optional; groups one continuous play |
| `position_seconds` | int | playhead position |
| `watch_seconds` | int | seconds watched *since the previous ping* |
| `value` | int | rating only, 1–5 |
| `client_event_id` | string | optional; the dedupe key |

There are only four event types. Impressions, likes, shares and follows were
social-feed metrics with no meaning for a club tracking whether its students
trained, so they are not part of this contract.

```bash
curl -X POST "$BASE/app/events" \
     -H "X-DARF-App-Key: $APP_KEY" -H 'Content-Type: application/json' \
     -d '{
       "app_user_id": "09c0a87c-…",
       "events": [
         { "video_id": "6954d450-…", "type": "view_start",
           "session_id": "s-88", "position_seconds": 0,
           "occurred_at": "2026-09-04T09:41:02Z", "client_event_id": "s-88-1" },
         { "video_id": "6954d450-…", "type": "progress",
           "session_id": "s-88", "position_seconds": 180, "watch_seconds": 180,
           "occurred_at": "2026-09-04T09:44:02Z", "client_event_id": "s-88-2" }
       ]
     }'
```

```json
{ "received": 2, "accepted": 2 }
```

`202 Accepted`. `received` is what you sent, `accepted` is what was newly
stored — replaying a batch returns `accepted: 0`, which is success, not an error.

**Events from an unactivated device are accepted, not rejected.** They are
stored with no student and no club, so they belong to nobody's numbers until
that device scans a code. This keeps a first-run buffer from being lost.

### Offline buffering and dedupe

The app is expected to buffer events while offline and flush them later, so
delivery is at-least-once:

1. Assign every event a **stable, unique `client_event_id`** at creation time —
   not at send time. A retry must reuse the same id.
2. Buffer locally; flush in batches of up to 500.
3. On a non-2xx response, keep the batch and retry with backoff. Resending is
   safe: duplicates are dropped on `client_event_id`.
4. Drop the local copy once the request returns 2xx.

`occurred_at` is when the event happened on the device, which is what the daily
rollups bucket by (UTC). A batch flushed days late still lands on the correct
day. Events without a `client_event_id` are always inserted, so omit it only for
events you will never retry.

### How events become metrics

Ingest resolves `app_user_id` to a student and club at the API boundary, then
recomputes the affected rollup cells immediately — `daily_video_stats` per
(video, watching club, day) and `student_video_stats` per (student, video, day).
Portal reads only ever touch those rollups, never the raw event table.

| The app sends | The portal shows |
|---|---|
| `view_start` | starts, active students, and the 100% point of the retention curve |
| `progress` | watch time (summed `watch_seconds`); furthest `position_seconds` sets the retention decile |
| `view_complete` | **practices** (a completed training), completion rate, and `points` — the video's own value, added to the student's leaderboard total |
| `rating` (`value` 1–5) | average rating and the star distribution |

A practice is a *completed* training: a `view_start` with no `view_complete`
earns no points and does not count on the leaderboard. For a faithful retention
curve, send `progress` pings during playback rather than one at the end, and
always include `session_id` so re-watches in the same day are not merged.
