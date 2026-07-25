-- Raw, append-only ingestion sink -------------------------------------------
CREATE TABLE analytics_events (
    id               uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    video_id         uuid NOT NULL REFERENCES videos (id) ON DELETE CASCADE,
    app_user_id      text NOT NULL,
    type             event_type NOT NULL,
    position_seconds int,
    watch_seconds    int,
    value            int,          -- rating 1..5
    session_id       text,
    platform         platform,
    language         app_language,
    country          text,         -- ISO-3166 alpha-2
    client_event_id  text,         -- optional client id for idempotent ingest
    occurred_at      timestamptz NOT NULL,
    received_at      timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX idx_events_video_time ON analytics_events (video_id, occurred_at);
CREATE INDEX idx_events_type_time  ON analytics_events (type, occurred_at);
CREATE INDEX idx_events_user       ON analytics_events (app_user_id);

-- Dedupe key: the same client event id is accepted at most once.
CREATE UNIQUE INDEX uq_events_client_event_id
    ON analytics_events (client_event_id)
    WHERE client_event_id IS NOT NULL;

-- Pre-aggregated rollup: analytics reads MUST hit this, never scan raw events -
CREATE TABLE daily_video_stats (
    video_id            uuid NOT NULL REFERENCES videos (id) ON DELETE CASCADE,
    date                date NOT NULL,
    impressions         int    NOT NULL DEFAULT 0,
    views               int    NOT NULL DEFAULT 0,   -- count of view_start
    unique_viewers      int    NOT NULL DEFAULT 0,   -- distinct app_user_id
    completes           int    NOT NULL DEFAULT 0,   -- count of view_complete
    total_watch_seconds bigint NOT NULL DEFAULT 0,
    likes               int    NOT NULL DEFAULT 0,
    shares              int    NOT NULL DEFAULT 0,
    follows_gained      int    NOT NULL DEFAULT 0,
    ratings_count       int    NOT NULL DEFAULT 0,
    ratings_sum         int    NOT NULL DEFAULT 0,
    -- viewers still watching at each 10% decile [0..9]
    retention_buckets   int[]  NOT NULL DEFAULT '{0,0,0,0,0,0,0,0,0,0}',
    updated_at          timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (video_id, date)
);

CREATE INDEX idx_daily_stats_date ON daily_video_stats (date);
