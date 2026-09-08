-- DARF Club Platform ----------------------------------------------------------
--
-- The product changed shape: the portal is no longer sold to individual
-- instructors but to football clubs whose students train in the mobile app.
-- Boxing is gone (football only), instructors become club accounts, and the
-- schema gains students, QR activation codes, credit/billing, special training
-- requests and a club mailbox.
--
-- This migration is a clean slate for the old instructor tables: they hold no
-- data worth carrying into the new model (their rows are seeded demo data), so
-- they are dropped rather than back-filled. Run `make reset && make up && make
-- seed` for a fresh, fully-populated database.

-- ---- 1. Drop the instructor-era objects -------------------------------------
DROP TABLE IF EXISTS daily_audience_stats CASCADE;
DROP TABLE IF EXISTS daily_video_stats    CASCADE;
DROP TABLE IF EXISTS analytics_events     CASCADE;
DROP TABLE IF EXISTS videos               CASCADE;
DROP TABLE IF EXISTS instructors          CASCADE;

DROP TYPE IF EXISTS sport, instructor_role, instructor_status, event_type,
                    platform, app_language, video_status CASCADE;

-- ---- 2. Enums ---------------------------------------------------------------
CREATE TYPE billing_plan  AS ENUM ('monthly', 'yearly');
CREATE TYPE club_status   AS ENUM ('pending', 'active', 'suspended');

-- owner: the club account holder; staff: additional club managers;
-- admin: DARF platform staff (no club).
CREATE TYPE user_role   AS ENUM ('owner', 'staff', 'admin');
CREATE TYPE user_status AS ENUM ('pending', 'active', 'suspended');

-- invited: has a code but has not opened the app yet.
CREATE TYPE student_status AS ENUM ('invited', 'active', 'inactive');

-- issued  → printed/sent, not scanned yet
-- active  → bound to one device
-- revoked → cancelled by the club (lost phone, left the club)
-- replaced→ superseded by a newer code (device or SIM change)
CREATE TYPE code_status AS ENUM ('issued', 'active', 'revoked', 'replaced');
CREATE TYPE code_reason AS ENUM ('initial', 'device_change', 'lost', 'other');

CREATE TYPE credit_reason AS ENUM ('plan_grant', 'purchase', 'issue', 'refund', 'adjustment');
CREATE TYPE order_status  AS ENUM ('pending', 'paid', 'cancelled');

CREATE TYPE request_status AS ENUM (
    'draft', 'submitted', 'in_review', 'quoted', 'accepted', 'declined', 'delivered'
);
CREATE TYPE request_complexity AS ENUM ('standard', 'advanced', 'expert');

CREATE TYPE message_sender AS ENUM ('platform', 'club');

CREATE TYPE video_status AS ENUM (
    'draft', 'uploading', 'processing', 'ready', 'published', 'archived', 'rejected', 'failed'
);

-- Only the four event kinds the club product actually reports on. Impressions,
-- likes, shares and follows were social-feed metrics with no meaning for a club
-- tracking whether its students trained.
CREATE TYPE event_type AS ENUM ('view_start', 'progress', 'view_complete', 'rating');

-- ---- 3. Clubs and users -----------------------------------------------------
CREATE TABLE clubs (
    id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    name            text NOT NULL,
    city            text,
    plan            billing_plan NOT NULL DEFAULT 'monthly',
    plan_started_at timestamptz  NOT NULL DEFAULT now(),
    -- Kit colours: chosen from the preset palette in the portal or set by hand.
    primary_color   text NOT NULL DEFAULT '#1877E0',
    secondary_color text NOT NULL DEFAULT '#0B1F3A',
    logo_url        text,
    status          club_status NOT NULL DEFAULT 'pending',
    created_at      timestamptz NOT NULL DEFAULT now(),
    updated_at      timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX idx_clubs_status ON clubs (status);

CREATE TRIGGER trg_clubs_updated_at
    BEFORE UPDATE ON clubs
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE TABLE users (
    id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    club_id       uuid REFERENCES clubs (id) ON DELETE CASCADE,
    email         citext NOT NULL UNIQUE,
    password_hash text   NOT NULL,
    name          text   NOT NULL,
    role          user_role   NOT NULL DEFAULT 'owner',
    status        user_status NOT NULL DEFAULT 'pending',
    created_at    timestamptz NOT NULL DEFAULT now(),
    updated_at    timestamptz NOT NULL DEFAULT now(),
    -- Every non-admin account belongs to exactly one club.
    CONSTRAINT users_club_required CHECK (role = 'admin' OR club_id IS NOT NULL)
);

CREATE INDEX idx_users_club   ON users (club_id);
CREATE INDEX idx_users_status ON users (status);

CREATE TRIGGER trg_users_updated_at
    BEFORE UPDATE ON users
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- Trainers are people, not accounts: a club uploads videos "of their trainer",
-- so the trainer is an attribution target for videos and their statistics.
CREATE TABLE trainers (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    club_id    uuid NOT NULL REFERENCES clubs (id) ON DELETE CASCADE,
    name       text NOT NULL,
    title      text,
    avatar_url text,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX idx_trainers_club ON trainers (club_id, created_at DESC);

CREATE TRIGGER trg_trainers_updated_at
    BEFORE UPDATE ON trainers
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- ---- 4. Students ------------------------------------------------------------
-- Deliberately minimal: a name is all the club has to give us. No birth date,
-- no phone, no email, no guardian details — the QR code is the identity.
CREATE TABLE students (
    id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    club_id      uuid NOT NULL REFERENCES clubs (id) ON DELETE CASCADE,
    name         text NOT NULL,
    squad        text,          -- optional group label, e.g. "U15"
    status       student_status NOT NULL DEFAULT 'invited',
    app_user_id  text UNIQUE,   -- assigned when a code is activated in the app
    activated_at timestamptz,
    created_at   timestamptz NOT NULL DEFAULT now(),
    updated_at   timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX idx_students_club   ON students (club_id, created_at DESC);
CREATE INDEX idx_students_status ON students (status);

CREATE TRIGGER trg_students_updated_at
    BEFORE UPDATE ON students
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- ---- 5. Activation codes (the QR codes) -------------------------------------
CREATE TABLE activation_codes (
    id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    club_id      uuid NOT NULL REFERENCES clubs (id) ON DELETE CASCADE,
    student_id   uuid NOT NULL REFERENCES students (id) ON DELETE CASCADE,
    code         text NOT NULL UNIQUE,
    status       code_status NOT NULL DEFAULT 'issued',
    reason       code_reason NOT NULL DEFAULT 'initial',
    -- Bound on first activation. A different device (new phone or new SIM)
    -- cannot reuse the code; the club has to issue a replacement.
    device_id    text,
    issued_at    timestamptz NOT NULL DEFAULT now(),
    activated_at timestamptz,
    revoked_at   timestamptz,
    replaces_id  uuid REFERENCES activation_codes (id) ON DELETE SET NULL
);

CREATE INDEX idx_codes_club    ON activation_codes (club_id, issued_at DESC);
CREATE INDEX idx_codes_student ON activation_codes (student_id, issued_at DESC);

-- At most one live code per student: issuing a replacement must first retire
-- the old one, which is what makes "changed phone → request a new QR" safe.
CREATE UNIQUE INDEX uq_live_code_per_student
    ON activation_codes (student_id)
    WHERE status IN ('issued', 'active');

-- ---- 6. QR credits and orders ----------------------------------------------
CREATE TABLE qr_orders (
    id                uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    club_id           uuid NOT NULL REFERENCES clubs (id) ON DELETE CASCADE,
    quantity          int  NOT NULL CHECK (quantity > 0),
    plan              billing_plan NOT NULL,   -- snapshot: pricing follows the plan
    unit_price_cents  int NOT NULL,
    discount_pct      int NOT NULL DEFAULT 0,
    subtotal_cents    int NOT NULL,
    total_cents       int NOT NULL,
    status            order_status NOT NULL DEFAULT 'pending',
    created_by        uuid REFERENCES users (id) ON DELETE SET NULL,
    created_at        timestamptz NOT NULL DEFAULT now(),
    paid_at           timestamptz
);

CREATE INDEX idx_orders_club ON qr_orders (club_id, created_at DESC);

-- Append-only ledger; a club's available codes = SUM(delta). Plan grants top it
-- up once per period, purchases add, issuing a code subtracts one.
CREATE TABLE qr_credits (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    club_id    uuid NOT NULL REFERENCES clubs (id) ON DELETE CASCADE,
    delta      int  NOT NULL,
    reason     credit_reason NOT NULL,
    period     text,          -- '2026-09' (monthly plan) or '2026' (yearly plan)
    order_id   uuid REFERENCES qr_orders (id) ON DELETE SET NULL,
    code_id    uuid REFERENCES activation_codes (id) ON DELETE SET NULL,
    note       text,
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX idx_credits_club ON qr_credits (club_id, created_at DESC);

-- One plan grant per club per period, so a repeated top-up is a no-op.
CREATE UNIQUE INDEX uq_plan_grant_period
    ON qr_credits (club_id, period)
    WHERE reason = 'plan_grant';

-- ---- 7. Videos --------------------------------------------------------------
-- club_id NULL marks a general DARF training every student sees; a club's own
-- uploads are visible only to that club's students.
CREATE TABLE videos (
    id               uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    club_id          uuid REFERENCES clubs (id) ON DELETE CASCADE,
    trainer_id       uuid REFERENCES trainers (id) ON DELETE SET NULL,
    title_ru         text NOT NULL,
    title_en         text,
    description_ru   text,
    description_en   text,
    skill_level      skill_level NOT NULL,
    tags             text[]      NOT NULL DEFAULT '{}',
    duration_seconds int NOT NULL DEFAULT 0,
    points           int NOT NULL DEFAULT 0,
    storage_key      text,
    playback_url     text,
    thumbnail_url    text,
    status           video_status NOT NULL DEFAULT 'draft',
    rejection_reason text,
    published_at     timestamptz,
    created_at       timestamptz NOT NULL DEFAULT now(),
    updated_at       timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX idx_videos_club      ON videos (club_id, created_at DESC);
CREATE INDEX idx_videos_trainer   ON videos (trainer_id);
CREATE INDEX idx_videos_status    ON videos (status);
CREATE INDEX idx_videos_published ON videos (published_at DESC) WHERE status = 'published';
CREATE INDEX idx_videos_tags      ON videos USING GIN (tags);

CREATE TRIGGER trg_videos_updated_at
    BEFORE UPDATE ON videos
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- ---- 8. Special training requests + club mailbox ---------------------------
CREATE TABLE training_requests (
    id                uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    club_id           uuid NOT NULL REFERENCES clubs (id) ON DELETE CASCADE,
    created_by        uuid REFERENCES users (id) ON DELETE SET NULL,
    title             text NOT NULL,
    description       text NOT NULL,
    skill_level       skill_level NOT NULL,
    tags              text[] NOT NULL DEFAULT '{}',
    equipment         text,
    athletes          int,
    -- The reference video the club records showing how the exercise is done.
    storage_key       text,
    playback_url      text,
    thumbnail_url     text,
    duration_seconds  int NOT NULL DEFAULT 0,
    media_status      video_status   NOT NULL DEFAULT 'draft',
    status            request_status NOT NULL DEFAULT 'draft',
    -- Filled in by the DARF experts when they price the implementation.
    complexity        request_complexity,
    quoted_price_cents int,
    expert_notes      text,
    reviewed_by       uuid REFERENCES users (id) ON DELETE SET NULL,
    reviewed_at       timestamptz,
    created_at        timestamptz NOT NULL DEFAULT now(),
    updated_at        timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX idx_requests_club   ON training_requests (club_id, created_at DESC);
CREATE INDEX idx_requests_status ON training_requests (status);

CREATE TRIGGER trg_requests_updated_at
    BEFORE UPDATE ON training_requests
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- The club's personal mailbox inside the platform: where the expert answer to a
-- training request (and its price) lands.
CREATE TABLE messages (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    club_id    uuid NOT NULL REFERENCES clubs (id) ON DELETE CASCADE,
    request_id uuid REFERENCES training_requests (id) ON DELETE CASCADE,
    sender     message_sender NOT NULL,
    author_id  uuid REFERENCES users (id) ON DELETE SET NULL,
    subject    text NOT NULL,
    body       text NOT NULL,
    read_at    timestamptz,
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX idx_messages_club    ON messages (club_id, created_at DESC);
CREATE INDEX idx_messages_unread  ON messages (club_id) WHERE read_at IS NULL AND sender = 'platform';
CREATE INDEX idx_messages_request ON messages (request_id);

-- ---- 9. Analytics -----------------------------------------------------------
CREATE TABLE analytics_events (
    id               uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    video_id         uuid NOT NULL REFERENCES videos (id) ON DELETE CASCADE,
    -- Resolved from app_user_id at ingest; NULL means the device is not linked
    -- to any student and the event is kept but never attributed to a club.
    student_id       uuid REFERENCES students (id) ON DELETE CASCADE,
    app_user_id      text NOT NULL,
    type             event_type NOT NULL,
    position_seconds int,
    watch_seconds    int,
    value            int,        -- rating 1..5
    session_id       text,
    client_event_id  text,
    occurred_at      timestamptz NOT NULL,
    received_at      timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX idx_events_video_time   ON analytics_events (video_id, occurred_at);
CREATE INDEX idx_events_student_time ON analytics_events (student_id, occurred_at);

CREATE UNIQUE INDEX uq_events_client_event_id
    ON analytics_events (client_event_id)
    WHERE client_event_id IS NOT NULL;

-- Per (video, watching club, day). The club dimension is what lets a club see
-- how ITS students used a general DARF training, not the platform total.
CREATE TABLE daily_video_stats (
    video_id            uuid NOT NULL REFERENCES videos (id) ON DELETE CASCADE,
    club_id             uuid REFERENCES clubs (id) ON DELETE CASCADE,
    date                date NOT NULL,
    starts              int    NOT NULL DEFAULT 0,
    completes           int    NOT NULL DEFAULT 0,
    unique_students     int    NOT NULL DEFAULT 0,
    total_watch_seconds bigint NOT NULL DEFAULT 0,
    ratings_count       int    NOT NULL DEFAULT 0,
    ratings_sum         int    NOT NULL DEFAULT 0,
    retention_buckets   int[]  NOT NULL DEFAULT '{0,0,0,0,0,0,0,0,0,0}',
    ratings_hist        int[]  NOT NULL DEFAULT '{0,0,0,0,0}',
    updated_at          timestamptz NOT NULL DEFAULT now()
);

-- NULLS NOT DISTINCT so the "unattributed" club bucket stays a single row.
CREATE UNIQUE INDEX uq_daily_video_stats
    ON daily_video_stats (video_id, club_id, date) NULLS NOT DISTINCT;

CREATE INDEX idx_daily_video_stats_date ON daily_video_stats (date);
CREATE INDEX idx_daily_video_stats_club ON daily_video_stats (club_id, date);

-- Per (student, video, day): the club-facing numbers. Keeping the video on the
-- key is what makes "how many different trainings did this student do" exact
-- over any window, instead of a per-day count that double-counts repeats.
CREATE TABLE student_video_stats (
    student_id    uuid NOT NULL REFERENCES students (id) ON DELETE CASCADE,
    video_id      uuid NOT NULL REFERENCES videos (id) ON DELETE CASCADE,
    -- Denormalised from students so club-wide queries never join the roster.
    club_id       uuid NOT NULL REFERENCES clubs (id) ON DELETE CASCADE,
    date          date NOT NULL,
    starts        int    NOT NULL DEFAULT 0,
    practices     int    NOT NULL DEFAULT 0,  -- completed trainings
    watch_seconds bigint NOT NULL DEFAULT 0,
    points_earned int    NOT NULL DEFAULT 0,
    updated_at    timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (student_id, video_id, date)
);

CREATE INDEX idx_svs_club_date    ON student_video_stats (club_id, date);
CREATE INDEX idx_svs_video_date   ON student_video_stats (video_id, date);
CREATE INDEX idx_svs_student_date ON student_video_stats (student_id, date);
