DROP TABLE IF EXISTS user_identities;
DROP TABLE IF EXISTS auth_tokens;

DROP INDEX IF EXISTS idx_refresh_tokens_family_id;
DROP INDEX IF EXISTS idx_refresh_tokens_user_family;

ALTER TABLE refresh_tokens
  DROP COLUMN IF EXISTS last_used_at,
  DROP COLUMN IF EXISTS ip_address,
  DROP COLUMN IF EXISTS user_agent,
  DROP COLUMN IF EXISTS family_id;

ALTER TABLE users
  DROP COLUMN IF EXISTS email_verified_at;
