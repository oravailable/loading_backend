-- Run against an existing database after making a pg_dump backup.
-- Optional fields remain NULL until publication; preserve ship creation date.
BEGIN;
ALTER TABLE containerships ALTER COLUMN capacity DROP NOT NULL;
ALTER TABLE containerships ALTER COLUMN capacity DROP DEFAULT;
ALTER TABLE containerships ALTER COLUMN formed_at DROP NOT NULL;
ALTER TABLE containerships ALTER COLUMN formed_at DROP DEFAULT;
ALTER TABLE users DROP COLUMN IF EXISTS created_at;
ALTER TABLE containerships DROP COLUMN IF EXISTS port;
ALTER TABLE containerships DROP COLUMN IF EXISTS container_type;
ALTER TABLE containerships DROP COLUMN IF EXISTS productivity_teu_per_hour;
ALTER TABLE containerships DROP COLUMN IF EXISTS vessel_type;
ALTER TABLE containerships DROP COLUMN IF EXISTS loading_time;
ALTER TABLE containerships DROP COLUMN IF EXISTS loading_time_minutes;
CREATE UNIQUE INDEX IF NOT EXISTS idx_one_draft_per_creator ON containerships(creator_id) WHERE status='draft';
COMMIT;
