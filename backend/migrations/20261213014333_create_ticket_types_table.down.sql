DROP FUNCTION IF EXISTS booking_tickets(UUID);
ALTER TABLE booking_seats DROP COLUMN IF EXISTS ticket_type;
DROP TABLE IF EXISTS ticket_types;
