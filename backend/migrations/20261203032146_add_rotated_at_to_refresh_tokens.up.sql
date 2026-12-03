-- When a refresh token was swapped for a new one, as opposed to revoked by signing out or a password change. A rotated
-- token sent again after a short grace means someone else has a copy, so every session the user has is revoked.
ALTER TABLE refresh_tokens ADD COLUMN IF NOT EXISTS rotated_at TIMESTAMPTZ;
