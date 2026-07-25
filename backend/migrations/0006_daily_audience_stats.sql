-- Complementary rollup for dimensional audience breakdowns (platform, language,
-- country) which daily_video_stats does not carry. Sport / skill_level
-- breakdowns are derived by joining videos, so they need no extra columns here.
-- Analytics reads for audience insights hit THIS rollup, never raw events.
CREATE TABLE daily_audience_stats (
    date          date NOT NULL,
    video_id      uuid NOT NULL REFERENCES videos (id) ON DELETE CASCADE,
    platform      platform,     -- nullable: unknown platform bucket
    language      app_language, -- nullable: unknown language bucket
    country       text,         -- nullable: unknown country bucket
    views         int    NOT NULL DEFAULT 0,
    watch_seconds bigint NOT NULL DEFAULT 0,
    completes     int    NOT NULL DEFAULT 0,
    updated_at    timestamptz NOT NULL DEFAULT now()
);

-- One row per distinct dimension combination per video per day. NULLS NOT
-- DISTINCT (PG15+) treats NULL dimension buckets as a single "unknown" bucket
-- so recompute upserts stay unique.
CREATE UNIQUE INDEX uq_daily_audience
    ON daily_audience_stats (date, video_id, platform, language, country)
    NULLS NOT DISTINCT;

CREATE INDEX idx_daily_audience_date ON daily_audience_stats (date);
