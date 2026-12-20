-- The Go application also applies these additive changes through AutoMigrate.
BEGIN;
ALTER TABLE users ADD COLUMN IF NOT EXISTS login VARCHAR(50);
ALTER TABLE users ADD COLUMN IF NOT EXISTS password_hash VARCHAR(100);
CREATE UNIQUE INDEX IF NOT EXISTS idx_users_login ON users(login);
COMMIT;
