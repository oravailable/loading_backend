-- Back up the database before applying this migration.
BEGIN;
ALTER TABLE containerships DROP COLUMN IF EXISTS created_at;
UPDATE containerships SET image_url = '/resources/icons/default.svg' WHERE image_url IS NULL;
UPDATE containerships SET video_url = '/resources/media/containerships-default.mp4' WHERE video_url IS NULL;
ALTER TABLE containerships ALTER COLUMN image_url SET NOT NULL;
ALTER TABLE containerships ALTER COLUMN video_url SET NOT NULL;
ALTER TABLE containerships ALTER COLUMN ship_type DROP NOT NULL;
ALTER TABLE containerships ALTER COLUMN short_description DROP NOT NULL;
ALTER TABLE containerships ALTER COLUMN capacity DROP NOT NULL;
ALTER TABLE containerships ALTER COLUMN draft DROP NOT NULL;
COMMIT;
