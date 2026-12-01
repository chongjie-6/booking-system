-- When staff checked the booking in at the door; NULL until then.
ALTER TABLE bookings ADD COLUMN IF NOT EXISTS checked_in_at TIMESTAMPTZ;

-- Staff look bookings up by the ref alone at the door; bookings_event_ref_idx leads with the event, so it can't serve that.
CREATE INDEX IF NOT EXISTS bookings_ref_idx ON bookings (upper(right(booking_id::text, 8)));
