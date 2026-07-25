-- Processing can fail (bad file, ffprobe error); give it a terminal state the
-- instructor can see and retry from, distinct from admin 'rejected'.
ALTER TYPE video_status ADD VALUE IF NOT EXISTS 'failed';
