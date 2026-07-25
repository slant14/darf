-- Extensions -----------------------------------------------------------------
CREATE EXTENSION IF NOT EXISTS citext;   -- case-insensitive email
CREATE EXTENSION IF NOT EXISTS pgcrypto; -- gen_random_uuid()

-- Enums ----------------------------------------------------------------------
CREATE TYPE sport AS ENUM ('soccer', 'boxing');

CREATE TYPE skill_level AS ENUM ('novice', 'beginner', 'intermediate', 'advanced', 'expert');

CREATE TYPE instructor_role AS ENUM ('instructor', 'admin');

CREATE TYPE instructor_status AS ENUM ('pending', 'active', 'suspended');

CREATE TYPE video_status AS ENUM (
    'draft', 'uploading', 'processing', 'ready', 'published', 'archived', 'rejected'
);

CREATE TYPE event_type AS ENUM (
    'impression', 'view_start', 'progress', 'view_complete',
    'like', 'unlike', 'follow', 'share', 'rating'
);

CREATE TYPE platform AS ENUM ('ios', 'android');

CREATE TYPE app_language AS ENUM ('ru', 'en');

-- Shared trigger: keep updated_at current on any UPDATE ----------------------
CREATE OR REPLACE FUNCTION set_updated_at() RETURNS trigger AS $$
BEGIN
    NEW.updated_at = now();
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;
