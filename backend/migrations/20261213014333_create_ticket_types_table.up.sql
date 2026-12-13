-- What a ticket is sold as (Adult, Child, ...) and what that takes off its seat's price. note says who can have one, e.g.
-- 'Under 15'. Staff manage these on the admin page; the prices here are samples.
CREATE TABLE IF NOT EXISTS ticket_types (
    ticket_type_id UUID PRIMARY KEY DEFAULT uuidv7(),
    name           TEXT NOT NULL UNIQUE,
    note           TEXT NOT NULL DEFAULT '',
    discount_cents INT  NOT NULL CHECK (discount_cents >= 0)
);
INSERT INTO ticket_types (name, note, discount_cents) VALUES
    ('Adult', '', 0), ('Student', 'with student ID', 350),
    ('Concession', 'with a seniors, pensioner or health care card', 450), ('Child', 'under 15', 500);

-- The type's name when the seat was sold, copied so renaming or deleting a type doesn't change past bookings. Seats sold
-- before ticket types were all full price; new ones must say.
ALTER TABLE booking_seats ADD COLUMN ticket_type TEXT NOT NULL DEFAULT 'Adult';
ALTER TABLE booking_seats ALTER COLUMN ticket_type DROP DEFAULT;

-- A booking's tickets by type, dearest first, e.g. '2 Adult, 1 Child', for its emails, the account page and the door.
CREATE OR REPLACE FUNCTION booking_tickets(p_booking_id UUID)
RETURNS TEXT
LANGUAGE sql STABLE AS $$
    SELECT string_agg(t.n || ' ' || t.ticket_type, ', ' ORDER BY t.price DESC, t.ticket_type)
    FROM (
        SELECT ticket_type, count(*) AS n, max(price_cents) AS price
        FROM booking_seats WHERE booking_id = p_booking_id GROUP BY ticket_type
    ) t
$$;
