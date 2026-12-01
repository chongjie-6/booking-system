-- Postgres doesn't index foreign keys on its own. Staff editing a screen's seats ask whether each has been sold, and
-- removing a seat checks booking_seats for it; both look up by seat.
CREATE INDEX IF NOT EXISTS booking_seats_seat_idx ON booking_seats (seat_id, room_id);
