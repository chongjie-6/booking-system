-- Ticket types for under-18s, which 18+ films don't sell. The sample Child type is one.
ALTER TABLE ticket_types ADD COLUMN under_18 BOOLEAN NOT NULL DEFAULT false;
UPDATE ticket_types SET under_18 = true WHERE name = 'Child';
