-- Set when the user opens a link emailed to their address; changing the address clears it. Accounts made before
-- verification existed count as verified, so they aren't locked out; new ones start unverified.
ALTER TABLE users ADD COLUMN IF NOT EXISTS email_verified BOOLEAN NOT NULL DEFAULT true;
ALTER TABLE users ALTER COLUMN email_verified SET DEFAULT false;

-- The address the user asked to change to. email stays the one they sign in and get resets with until a link sent here
-- is opened, so a mistyped address can't lock them out. Asking again replaces it.
ALTER TABLE users ADD COLUMN IF NOT EXISTS pending_email TEXT;

-- Only the SHA-256 of each token is stored, like reset tokens. email is the address the link went to; it verifies only
-- while that's still the user's email or pending_email.
CREATE TABLE IF NOT EXISTS email_verification_tokens (
    token_hash CHAR(64)    PRIMARY KEY,
    user_id    UUID        NOT NULL REFERENCES users (user_id) ON DELETE CASCADE,
    email      TEXT        NOT NULL,
    expires_at TIMESTAMPTZ NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- Postgres doesn't index foreign keys on its own; using a link deletes the user's other tokens by user_id
CREATE INDEX IF NOT EXISTS email_verification_tokens_user_idx ON email_verification_tokens (user_id);
