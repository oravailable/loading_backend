BEGIN;

LOCK TABLE containership_likes IN ACCESS EXCLUSIVE MODE;

DO $$
BEGIN
    IF EXISTS (
        SELECT 1 FROM information_schema.columns
        WHERE table_schema = current_schema()
          AND table_name = 'containership_likes'
          AND column_name = 'service_id'
    ) THEN
        IF EXISTS (SELECT 1 FROM containership_likes WHERE service_id IS NOT NULL
                   AND service_id IS DISTINCT FROM containership_id) THEN
            RAISE EXCEPTION 'Legacy service_id differs from containership_id';
        END IF;
        ALTER TABLE containership_likes DROP COLUMN service_id;
    END IF;
END $$;

CREATE UNIQUE INDEX IF NOT EXISTS idx_containership_like
    ON containership_likes (user_id, containership_id);

COMMIT;
