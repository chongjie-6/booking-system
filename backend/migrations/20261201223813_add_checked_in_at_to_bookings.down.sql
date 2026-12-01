DROP INDEX IF EXISTS bookings_ref_idx;
ALTER TABLE bookings DROP COLUMN IF EXISTS checked_in_at;
