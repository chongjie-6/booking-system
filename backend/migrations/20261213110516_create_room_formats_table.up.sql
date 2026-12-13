-- Which formats each screen can show, e.g. a 3D screen shows 3D and Standard. Showings are checked against it when
-- they're saved rather than by a foreign key from events, so a screen can drop a format it has shown in the past.
CREATE TABLE IF NOT EXISTS room_formats (
    room_id   UUID NOT NULL REFERENCES rooms (room_id) ON DELETE CASCADE,
    format_id UUID NOT NULL REFERENCES event_formats (format_id) ON DELETE CASCADE,
    PRIMARY KEY (room_id, format_id)
);

-- Existing screens keep showing every format until staff say otherwise.
INSERT INTO room_formats (room_id, format_id) SELECT room_id, format_id FROM rooms CROSS JOIN event_formats;
