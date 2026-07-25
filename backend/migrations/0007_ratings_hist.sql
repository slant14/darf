-- Store the 1..5 rating distribution in the rollup so the video deep-dive's
-- ratings histogram is served from daily_video_stats, not raw events.
ALTER TABLE daily_video_stats
    ADD COLUMN ratings_hist int[] NOT NULL DEFAULT '{0,0,0,0,0}';
