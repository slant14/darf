CREATE TABLE videos (
    id               uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    instructor_id    uuid NOT NULL REFERENCES instructors (id) ON DELETE CASCADE,
    title_ru         text NOT NULL,
    title_en         text,
    description_ru   text,
    description_en   text,
    sport            sport       NOT NULL,
    skill_level      skill_level NOT NULL,
    tags             text[]      NOT NULL DEFAULT '{}',
    duration_seconds int         NOT NULL DEFAULT 0,
    points           int         NOT NULL DEFAULT 0,
    is_free          boolean     NOT NULL DEFAULT false,
    storage_key      text,
    playback_url     text,
    hls_url          text,
    thumbnail_url    text,
    status           video_status NOT NULL DEFAULT 'draft',
    rejection_reason text,
    published_at     timestamptz,
    created_at       timestamptz NOT NULL DEFAULT now(),
    updated_at       timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX idx_videos_instructor    ON videos (instructor_id, created_at DESC);
CREATE INDEX idx_videos_status        ON videos (status);
CREATE INDEX idx_videos_sport         ON videos (sport);
CREATE INDEX idx_videos_skill_level   ON videos (skill_level);
CREATE INDEX idx_videos_published     ON videos (published_at DESC) WHERE status = 'published';
CREATE INDEX idx_videos_tags          ON videos USING GIN (tags);

CREATE TRIGGER trg_videos_updated_at
    BEFORE UPDATE ON videos
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();
