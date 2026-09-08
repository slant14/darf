# DARF mobile app — functional requirements

Requirements for the **DARF Flutter app** against the DARF Club Platform
backend. The backend is built, seeded and running; the app is not wired to it
yet. This document is the work list.

Authoritative contract: [`docs/MOBILE_API.md`](docs/MOBILE_API.md). Where this
document and that one disagree, the API doc wins — it was written from the
handler code.

---

## 0. Context: what the product is now

DARF was an AI-camera fitness app with no backend. It now gains a backend and a
new content type: **video trainings**, delivered per football club.

- The customer is a **football club**, not a coach. A club buys a subscription
  and manages its own roster in a web portal.
- A **student never signs up**. The club prints a QR code for each student; the
  student scans it once and the app is bound to that code from then on. There is
  no email, no password, no account recovery in the app.
- The app is **football only**. An earlier brief had two disciplines (soccer and
  boxing) and a social feed with likes, shares and follows. Both are gone. Do
  not build, keep, or reference them.
- Everything the club sees about a student — practices, watch time, points,
  leaderboard position — is derived from events **this app** reports. If the app
  does not report an event, it did not happen.

---

## 1. Global rules

| Rule | Value |
|---|---|
| Base URL | `{API_BASE}/api/v1` — dev: `http://localhost:8080/api/v1` |
| App key | every request sends `X-DARF-App-Key: <APP_API_KEY>` (dev: `darf-dev-app-key`) |
| Student identity | `app_user_id` (uuid) from activation — query param on GETs, body field on `POST /app/events` |
| Encoding | JSON, snake_case, UTF-8 |
| Language | Russian is canonical; every bilingual field arrives as `{ "ru": …, "en": … }` with `en` already falling back to `ru`. Render the user's locale directly — **do not** write a null-fallback branch. |
| Errors | `{ "error": { "code", "message", "details" } }` |

**R1.1** The app key must be build-time configuration, not hard-coded in a
committed source file, and must differ per environment.

**R1.2** `app_user_id` is not a secret token — it is the student's id, sent in
the clear and guarded only by the shared app key. Store it in secure storage
anyway, but do not design any flow that assumes it authenticates the student.

**R1.3** There is no refresh, expiry or logout on this surface. Once activated,
the stored `app_user_id` is valid until the club revokes the code.

**R1.4** The `/app` endpoints are **not** rate limited today. Handle `429`
defensively but do not build backoff UI around it.

---

## 2. Activation (QR)

The entire sign-in. Four ways in, one result.

**R2.1 Scan.** A camera scanner reads the QR code on the student's card. The
code encodes a URL: `https://app.darf.app/activate?code=XXXX-XXXX-XXXX`
(the base is server-configured via `ACTIVATION_BASE_URL`). Parse the `code`
query parameter out of the scanned URL. Accept a bare code too, in case the
symbol was re-encoded without the URL.

**R2.2 Deep link.** Register the activation URL as a deep link / universal link
so tapping it (from a photo, chat, or email) opens the app straight into
activation with the code prefilled.

**R2.3 Manual entry.** Offer a typed fallback for a damaged or unreadable
symbol. The format is three groups of four: `XXXX-XXXX-XXXX`. The alphabet is
`ACDEFGHJKMNPQRSTWXYZ2345679` — 27 characters, excluding `B`, `I`, `L`, `O`,
`U`, `V`, `0`, `1` and `8` because they are easy to misread off a printed card.
Reject those nine on input rather than auto-correcting between them, and say
which character was wrong. Uppercase and insert the dashes as the student
types. Case and surrounding whitespace do not
matter; the server upper-cases and trims.

**R2.4 Device id.** Generate a stable per-install device identifier, persist it,
and send it as `device_id`. It must survive app updates and must not change on
every launch.

**R2.5 The call.**

```
POST /app/activate
{ "code": "ERR9-HSSM-6GN9", "device_id": "<stable per-install id>" }
```

```json
200 {
  "app_user_id": "09c0a87c-…",
  "student": { "id": "…", "name": "Софья Белова", "squad": "U13" },
  "club": { "id": "…", "name": "ФК Северная Звезда",
            "primary_color": "#1877E0", "secondary_color": "#0B1F3A",
            "logo_url": null }
}
```

Persist `app_user_id`, the student block and the club block.

**R2.6 Idempotent replay.** Activating again with the **same** `device_id`
returns the same identity. It is safe to retry after a failed write or a
reinstall on the same handset — so on a network error, retry rather than
telling the student their code is spent.

**R2.7 Failure states.** Each needs its own message; do not collapse them into
one generic error.

| Response | `details.reason` | What the student is told |
|---|---|---|
| `404 not_found` | — | This code was not recognised. Check the characters and try again. |
| `409 conflict` | `device_mismatch` | This code is already in use on another phone. Ask your club for a new one. |
| `409 conflict` | `code_retired` | This code is no longer valid. Ask your club for a new one. |
| `422 validation_error` | — | Code and device id are both required (a client bug — should not reach the student). |

**R2.8** There is **no way to move a code to a new device from the app.** A new
phone, a wipe, or a lost handset means the club issues a replacement code in the
portal. Any "change device" affordance in the app must say exactly that and must
not imply the app can do it.

---

## 3. Session state

**R3.1** The app has exactly three states, and the launch path must resolve to
one of them without a spinner that can hang:

| State | Condition | Behaviour |
|---|---|---|
| Unactivated | no stored `app_user_id` | scanner / manual entry screen; the feed is browsable in preview (§4.2) |
| Activated | stored `app_user_id` returns `200` | full app |
| Orphaned | stored `app_user_id` returns `404` from `GET /app/me` | clear stored identity, return to the scanner |

**R3.2** Validate on launch with `GET /app/me?app_user_id=…`. A network failure
is **not** an orphaned identity: stay Activated and keep working from cached
data.

**R3.3 Revocation does not reach an already-activated device — verified.**
Revoking or replacing a code in the portal only stops that code being *scanned
again*. The phone that already scanned it keeps a `200` on `/app/me`, keeps the
full club feed, and keeps having its events accepted and attributed. A `404`
therefore means the student row was deleted or its `app_user_id` cleared —
**not** that the club revoked the code.

Consequences for the app:

- Do not build a "your club revoked this code" screen driven by `/app/me`. It
  will not fire.
- Do not tell a student that reporting a lost phone will stop the finder using
  the app. It does not, today.
- Treat the Orphaned state as "this identity no longer exists" and nothing more
  specific.

This is a backend gap, not something the app can work around — see §8.

**R3.4**
```
GET /app/me?app_user_id=<uuid>
200 { "student": { "id": "…", "name": "…", "squad": "U13" } }
```
`squad` is nullable. Name and squad are the only student facts the API exposes —
there is no avatar, age, email or editable profile, and the app must not invent
a profile editor.

---

## 4. Training feed

```
GET /app/content?app_user_id=<uuid>&level=<level>&limit=20&cursor=<opaque>
```

**R4.1 Card shape.**

```json
{
  "id": "c8d9964e-…",
  "title": { "ru": "Вратарь: игра ногами", "en": "Goalkeeper: playing out" },
  "description": { "ru": "…", "en": "…" },
  "skill_level": "advanced",
  "tags": ["Вратарь", "Пас", "Приём мяча"],
  "duration_seconds": 900,
  "points": 300,
  "thumbnail_url": "https://…/thumbnail.jpg",
  "playback_url": "https://…/master.mp4",
  "source": "club",
  "trainer_name": "Елена Ким"
}
```

**R4.2 `app_user_id` widens the feed.** Without it the response is the general
DARF library only — use that for a pre-activation preview so a student can see
what the app is before they scan. With it, the student's own club's trainings
are merged in. `source` is `general` (DARF library, every club sees it) or
`club` (filmed by this student's own club); surface the difference, since a club
training is the one the student's own coach made.

**R4.3 Pagination.** Newest first. `limit` defaults to 20, caps at 100 (an
out-of-range or unparseable value silently falls back, it is not an error). Pass
the returned `next_cursor` back as `cursor`; `null` means the end. A malformed
cursor is `400 bad_request` — treat it as a client bug, reset to page one.

**R4.4 Filtering.** `level` accepts one of `novice`, `beginner`,
`intermediate`, `advanced`, `expert`; anything else is `422`. There is **no**
tag filter, text search, or sort parameter on this endpoint — filter or search
client-side within loaded pages, or do not offer it.

**R4.5 Tags are Russian keys.** The API returns the canonical RU tag string, not
a localised label and not a slug. The set is closed (17 values) and there is no
endpoint that serves it, so the app must ship this map:

| RU (as returned) | EN |
|---|---|
| Пас | Passing |
| Приём мяча | First touch |
| Дриблинг | Dribbling |
| Удар по воротам | Finishing |
| Слабая нога | Weak foot |
| Работа ног | Footwork |
| Защита | Defending |
| Атака | Attacking |
| Стандарты | Set pieces |
| Вратарь | Goalkeeping |
| Разминка | Warm-up |
| Кардио | Cardio |
| Выносливость | Endurance |
| Скорость | Speed |
| Медленный темп | Slow tempo |
| Быстрый темп | Fast tempo |
| До 10 минут | Under 10 min |

An unrecognised tag must render as its raw RU string rather than being dropped.

**R4.6 Nullability.** `playback_url` and `thumbnail_url` are typed nullable.
Only `published` videos are returned and publishing requires processed media, so
`playback_url` is populated in practice — but null-guard the thumbnail and show
a placeholder.

**R4.7 Points.** `points` is an author-set integer (≥ 0) per training, awarded
only on completion (§6). Show it on the card so the student knows what a
training is worth before starting it.

---

## 5. Club identity

**R5.1** The app themes itself with the student's club: `primary_color` and
`secondary_color` are hex strings, `logo_url` is nullable. A student opening
DARF sees their own club's colours and crest.

**R5.2** Both colours are club-editable in the portal and are arbitrary
6-digit `#RRGGBB` (server-validated to that exact shape, never shorthand or
named) — they are not drawn from a fixed palette. Compute foreground contrast at runtime rather
than assuming a light or dark accent, and keep the app legible if a club picks
something extreme.

**R5.3** Cache the club block from activation. It is only re-fetched by
re-activating, so a colour change in the portal will not reach an already-active
install until then — acceptable; do not build a polling loop for it.

**R5.4** With no club (unactivated preview), fall back to DARF's own branding.

---

## 6. Event reporting

This is the highest-value part of the work: every number the club sees comes
from here.

```
POST /app/events
{ "app_user_id": "…", "events": [ … ] }
→ 202 { "received": 2, "accepted": 2 }
```

**R6.1 Exactly four event types.** `view_start`, `progress`, `view_complete`,
`rating`. Any other value is `422`. Impressions, likes, shares and follows were
social-feed metrics and are not part of this product.

**R6.2 Event fields.**

| Field | Type | Required | Notes |
|---|---|---|---|
| `video_id` | uuid | yes | |
| `type` | enum | yes | the four above |
| `occurred_at` | RFC 3339 | yes | when it happened **on the device** |
| `session_id` | string | no | groups one continuous play |
| `position_seconds` | int | no | playhead position |
| `watch_seconds` | int | no | seconds watched **since the previous ping** |
| `value` | int | rating only | 1–5, else `422` |
| `client_event_id` | string | no | the dedupe key |

**R6.3 What to emit, when.**

| Moment | Event |
|---|---|
| playback actually starts (first frame, not tap) | `view_start` with `position_seconds: 0` |
| during playback, periodically | `progress` with the current `position_seconds` and the `watch_seconds` **elapsed since the last ping** |
| the training is finished | `view_complete` with the final `position_seconds` and the trailing `watch_seconds` |
| the student rates it | `rating` with `value` 1–5 |

**R6.4 `watch_seconds` is a delta, not a total.** The server sums it. Sending a
running total inflates every club's watch-time figure. Count only time the video
is actually playing — exclude pause, background and seek.

**R6.5 `session_id` per continuous play.** Generate a new id each time playback
starts and reuse it for every event of that play. Without it the server groups
by student, which merges same-day re-watches into one session and flattens the
retention curve.

**R6.6 Retention depends on `progress` pings.** The server maps the furthest
`position_seconds` in a session to a 10% decile. A single ping at the end
produces a useless curve. Send periodic pings during playback (every ~10–30s is
reasonable) with an honest playhead.

**R6.7 A practice is a completion.** `view_complete` is what counts as a
practice, awards the video's `points`, and moves the student on their club's
leaderboard. A `view_start` with no `view_complete` earns nothing. Only emit
`view_complete` when the training was genuinely finished — do not fire it on
skip-to-end or on dispose.

**R6.8 Batching.** 1–500 events per request, body capped at 4 MB. `202` is
success. `received` is what was sent; `accepted` is what was newly stored — a
replay returning `accepted: 0` is **success, not an error**.

**R6.9 Pre-activation events are accepted, not rejected.** Events sent with an
`app_user_id` that has not activated are stored unattributed. Buffer and flush
first-run events normally rather than discarding them.

---

## 7. Offline buffering

Delivery is at-least-once. The app is expected to work on a pitch with no
signal.

**R7.1** Assign every event a **stable, unique `client_event_id` at creation
time**, never at send time. A retry must reuse the same id — this is the only
thing preventing double-counted practices.

**R7.2** Persist the buffer to disk (not memory) so a crash or force-quit does
not lose it, and flush in batches of up to 500.

**R7.3** On any non-2xx, keep the batch and retry with backoff. Resending is
safe. Drop the local copy only after a 2xx.

**R7.4** `occurred_at` is device time and is what the daily rollups bucket by
(UTC). A batch flushed days late still lands on the correct day — so send the
real original timestamp, never the flush time. Send `occurred_at` in UTC.

**R7.5** Events without a `client_event_id` are always inserted. Omit it only
for an event that will never be retried; in practice, always set it.

**R7.6** Cap the buffer and define an eviction policy for a device that is
offline for weeks. Prefer dropping `progress` pings over `view_complete` and
`rating`, which carry the points.

---

## 8. Not available from the API — do not build these

The backend has no endpoint for the following. Do not invent a client-side
version, and do not ship UI that implies it exists.

| Wanted | Status |
|---|---|
| Student's own points total, rank, or the club leaderboard | **Not exposed to the app.** The leaderboard is portal-only, behind club JWT auth. The app can show a training's `points` but not the student's standing. Needs a new endpoint. |
| Training history / "trainings I completed" | Not exposed. The app would have to keep its own local record. |
| Favourites, likes, follows, comments, sharing | Removed with the instructor product. Not coming back. |
| Search, tag filtering, or sorting server-side | Not on `/app/content`. Only `level` + cursor pagination. |
| Profile editing, avatar, password | No student profile beyond name and squad. |
| Moving a code to a new device | Portal-only; the club reissues. |
| Push notifications | No device-token registration endpoint. |
| Offline video download | No signed download endpoint; `playback_url` is a plain public object URL. |
| Tag vocabulary endpoint | None — ship the map in §4.5. |
| Cutting off a revoked device | **Missing, and it matters.** Revocation is not enforced on `/app/*` (§3.3): a lost or stolen phone keeps full access. Needs the app contract to check code liveness before serving a student. Raise it before shipping any lost-phone messaging. |

If a screen needs one of these, raise it as a backend change first rather than
faking it.

---

## 9. Reference

**Skill levels** (ordered): `novice` · `beginner` · `intermediate` ·
`advanced` · `expert`

**Error codes**

| Code | HTTP | Meaning |
|---|---|---|
| `unauthorized` | 401 | missing or wrong app key |
| `validation_error` | 422 | a field failed validation |
| `bad_request` | 400 | malformed body or cursor |
| `not_found` | 404 | unknown code, or a device that has not activated |
| `conflict` | 409 | code unusable on this device — see `details.reason` |
| `internal_error` | 500 | server failure |

**Dev environment.** `make up && make seed` brings up the API on
`http://localhost:8080`. Seeded students exist with unscanned codes; pull one
with:

```bash
docker compose exec -T postgres psql -U darf -d darf -At \
  -c "select code from activation_codes where status='issued' limit 1"
```

The portal (http://localhost:5173, `owner@severnaya.club` / `darf-dev-2026`) can
issue and revoke codes to exercise the failure states in §2.7.

---

## 10. Acceptance checklist

- [ ] Scanning a printed code activates and lands on the feed; the same code
      scanned on a second device shows the `device_mismatch` message.
- [ ] A revoked code, on next launch, clears the identity and returns to the
      scanner with an explanation.
- [ ] Manual entry accepts a hand-typed code and does not auto-correct between
      the excluded characters.
- [ ] The feed shows general and club trainings, labelled, and paginates to the
      end without duplicates or gaps.
- [ ] The app renders in the club's colours with its crest.
- [ ] Watching one training start-to-finish produces exactly one `view_start`,
      several `progress` pings, and one `view_complete`, all sharing one
      `session_id` — verify in the portal that it lands as **one** practice with
      the right points and a rising retention curve.
- [ ] Airplane mode during a session: events buffer, survive a force-quit, and
      flush on reconnect with `accepted` equal to the number of new events.
- [ ] Re-flushing the same buffer returns `accepted: 0` and does not
      double-count in the portal.
- [ ] Russian renders correctly throughout; the EN toggle never shows an empty
      string.
