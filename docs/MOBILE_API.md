# DARF mobile contract

The API surface the **DARF Flutter app** consumes. It is built and documented
here but deliberately **not wired into the app** (brief §6, §12).

Everything lives under `/api/v1/app` and is separate from the instructor
portal's own endpoints: no JWT, no cookies, no per-coach ownership rules.

- **Base URL** — `http://localhost:8080/api/v1` in development
- **Auth** — every request sends `X-DARF-App-Key: <key>`, configured as
  `APP_API_KEY` on the server (compose default: `darf-dev-app-key`). A missing
  or wrong key is `401 unauthorized`. The comparison is constant-time.
- **Encoding** — JSON, snake_case, UTF-8. Russian text is canonical.
- **Errors** — the same envelope as the rest of the API:

```json
{ "error": { "code": "validation_error", "message": "invalid sport", "details": {} } }
```

| Code | HTTP | Meaning |
|---|---|---|
| `unauthorized` | 401 | missing or wrong app key |
| `validation_error` | 422 | a field failed validation |
| `bad_request` | 400 | malformed body or cursor |
| `not_found` | 404 | unknown or non-active instructor |
| `rate_limited` | 429 | too many requests |
| `internal_error` | 500 | unexpected server failure |

### Bilingual fields

App-facing bilingual fields are **always both populated**: when a coach has not
supplied an English string, `en` falls back to the Russian text rather than
being `null`. The app can render `en` directly without a fallback branch.

```json
"title": { "ru": "Базовый прямой удар", "en": "The basic straight punch" }
```

---

## `GET /app/content`

The published lesson feed, newest first by `published_at`. Only `published`
videos are ever returned.

| Query | Type | Notes |
|---|---|---|
| `sport` | `soccer` \| `boxing` | optional filter |
| `level` | `novice` \| `beginner` \| `intermediate` \| `advanced` \| `expert` | optional filter |
| `limit` | int | default 20, max 100 |
| `cursor` | string | opaque; from the previous response's `next_cursor` |

```bash
curl "$BASE/app/content?sport=boxing&level=novice&limit=2" \
     -H "X-DARF-App-Key: $APP_KEY"
```

```json
{
  "items": [
    {
      "id": "e287902a-7fef-46f4-b71e-bee4d4e4be27",
      "title": { "ru": "Стойка и защита руками", "en": "Stance and hand defence" },
      "description": { "ru": "Как держать руки…", "en": "Hand position that…" },
      "sport": "boxing",
      "skill_level": "novice",
      "tags": ["Защита", "Руки", "До 10 минут"],
      "duration_seconds": 540,
      "points": 150,
      "is_free": true,
      "thumbnail_url": "http://localhost:9000/darf/videos/seed-07/thumbnail.jpg",
      "playback_url": "http://localhost:9000/darf/videos/seed-07/master.mp4",
      "instructor": {
        "id": "43276458-d953-4ee3-8bbf-333f8199d596",
        "name": { "ru": "Рики", "en": "Ricky" },
        "sport": "boxing",
        "accent_color": "#B71C1C",
        "verified": true
      }
    }
  ],
  "next_cursor": "MjAyNi0wNy0yM1QwOTo0MDoxMlp8ZTI4NzkwMmE…"
}
```

**Pagination.** Keep requesting with `cursor=<next_cursor>` until `next_cursor`
is `null`. The cursor is a keyset over `(published_at, id)`, so pages never skip
or duplicate a lesson when new ones are published mid-scroll. Treat it as
opaque — its encoding is not part of the contract.

**Notes for the app.**
- `tags` are the canonical **Russian** tag strings; the app owns their display
  translation. The closed vocabulary is in brief §3.
- `is_free: false` means premium-gated — enforce entitlement before playback.
- `points` feeds the DU level formula `1 + floor(total_points / 1000)`.
- `playback_url` is a single progressive MP4. ABR/HLS is out of scope; `hls_url`
  exists in the schema for later and is not surfaced here.
- Use `instructor.accent_color` for the coach's card treatment, and remember the
  app renders a `Тренер` prefix over the bare stored name (`ТренерРич`).

---

## `GET /app/instructors/{id}`

A coach's public profile. Non-active accounts (pending or suspended) return
`404` rather than leaking their existence.

```json
{
  "id": "43276458-d953-4ee3-8bbf-333f8199d596",
  "name": { "ru": "Рики", "en": "Ricky" },
  "sport": "boxing",
  "bio": { "ru": "Бокс: защита, работа ног…", "en": "Boxing: defence, footwork…" },
  "avatar_url": null,
  "accent_color": "#B71C1C",
  "verified": true
}
```

Email, role and account status are never exposed on this surface.

---

## `POST /app/events`

The analytics sink. Everything the portal reports is derived from these events,
so this is the only write the app makes.

**Envelope.** One request carries one `app_user_id` and its device dimensions;
per-event fields carry the rest.

| Field | Type | Notes |
|---|---|---|
| `app_user_id` | string | **required**, stable per install/account |
| `platform` | `ios` \| `android` | optional |
| `language` | `ru` \| `en` | optional |
| `country` | string | optional, ISO-3166 alpha-2 |
| `events` | array | **required**, 1–500 items |

**Event.**

| Field | Type | Notes |
|---|---|---|
| `video_id` | uuid | **required** |
| `type` | enum | **required**, see below |
| `occurred_at` | RFC 3339 | **required**, when it happened *on the device* |
| `session_id` | string | optional; groups one continuous play |
| `position_seconds` | int | playhead position |
| `watch_seconds` | int | seconds watched *since the previous ping* |
| `value` | int | rating only, 1–5 |
| `client_event_id` | string | optional; the dedupe key |

Event types: `impression`, `view_start`, `progress`, `view_complete`, `like`,
`unlike`, `follow`, `share`, `rating`.

```bash
curl -X POST "$BASE/app/events" \
     -H "X-DARF-App-Key: $APP_KEY" -H 'Content-Type: application/json' \
     -d '{
       "app_user_id": "device-4f21",
       "platform": "ios", "language": "ru", "country": "RU",
       "events": [
         { "video_id": "e287902a-…", "type": "view_start",
           "session_id": "s-88", "position_seconds": 0,
           "occurred_at": "2026-07-23T09:41:02Z", "client_event_id": "s-88-1" },
         { "video_id": "e287902a-…", "type": "progress",
           "session_id": "s-88", "position_seconds": 180, "watch_seconds": 180,
           "occurred_at": "2026-07-23T09:44:02Z", "client_event_id": "s-88-2" }
       ]
     }'
```

```json
{ "received": 2, "accepted": 2 }
```

`202 Accepted`. `received` is what you sent, `accepted` is what was newly
stored — replaying a batch returns `accepted: 0`, which is success, not an error.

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

Ingest recomputes the affected `(video_id, date)` rollup cells immediately;
portal reads only ever touch those rollups, never the raw event table.

| The app sends | The portal shows |
|---|---|
| `impression` | impressions; CTR = views ÷ impressions |
| `view_start` | views, unique viewers, and the 100% point of the retention curve |
| `progress` | watch time (summed `watch_seconds`); furthest `position_seconds` sets the retention decile |
| `view_complete` | completions; completion rate = completes ÷ views |
| `like` / `unlike` | likes (an unlike decrements) |
| `share`, `follow` | shares, followers gained |
| `rating` (`value` 1–5) | average rating and the star distribution |

For a faithful retention curve, send `progress` pings during playback rather
than one at the end, and always include `session_id` so re-watches in the same
day are not merged.
