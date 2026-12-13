DROP TRIGGER IF EXISTS keep_built_in_format ON event_formats;
DROP FUNCTION IF EXISTS keep_built_in_format();
ALTER TABLE event_formats DROP COLUMN IF EXISTS built_in;
