CREATE TABLE instructors (
    id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    email         citext NOT NULL UNIQUE,
    password_hash text   NOT NULL,
    name_ru       text   NOT NULL,
    name_en       text,
    sport         sport  NOT NULL,
    bio_ru        text,
    bio_en        text,
    avatar_url    text,
    accent_color  text   NOT NULL DEFAULT '#22E06B',
    verified      boolean NOT NULL DEFAULT false,
    role          instructor_role   NOT NULL DEFAULT 'instructor',
    status        instructor_status NOT NULL DEFAULT 'pending',
    created_at    timestamptz NOT NULL DEFAULT now(),
    updated_at    timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX idx_instructors_status ON instructors (status);
CREATE INDEX idx_instructors_role   ON instructors (role);
CREATE INDEX idx_instructors_sport  ON instructors (sport);

CREATE TRIGGER trg_instructors_updated_at
    BEFORE UPDATE ON instructors
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();
