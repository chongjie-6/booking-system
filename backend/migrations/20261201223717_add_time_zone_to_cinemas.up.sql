-- Each cinema's IANA time zone, e.g. Australia/Perth. Showings are stored as instants; this is the clock their times are
-- shown on, opening hours are kept in, and staff schedule by. The CHECK fails for a zone Postgres doesn't know.
-- Existing cinemas get their state's zone.
ALTER TABLE cinemas ADD COLUMN time_zone TEXT NOT NULL DEFAULT 'Australia/Sydney'
    CHECK (timestamptz '2000-01-01 00:00Z' AT TIME ZONE time_zone IS NOT NULL);
UPDATE cinemas SET time_zone = CASE state
    WHEN 'VIC' THEN 'Australia/Melbourne' WHEN 'QLD' THEN 'Australia/Brisbane' WHEN 'SA' THEN 'Australia/Adelaide'
    WHEN 'WA' THEN 'Australia/Perth' WHEN 'TAS' THEN 'Australia/Hobart' WHEN 'NT' THEN 'Australia/Darwin'
    ELSE 'Australia/Sydney' END;

-- The default only filled existing rows; new cinemas must say which clock they keep.
ALTER TABLE cinemas ALTER COLUMN time_zone DROP DEFAULT;
