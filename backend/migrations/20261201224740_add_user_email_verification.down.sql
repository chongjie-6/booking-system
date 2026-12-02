DROP TABLE IF EXISTS email_verification_tokens;

ALTER TABLE users DROP COLUMN IF EXISTS pending_email;
ALTER TABLE users DROP COLUMN IF EXISTS email_verified;
