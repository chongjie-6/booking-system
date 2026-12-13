-- The formats every cinema starts with. Staff can reprice them but not rename or delete them; the trigger holds that
-- for every write, not just the admin API.
ALTER TABLE event_formats ADD COLUMN built_in BOOLEAN NOT NULL DEFAULT false;
UPDATE event_formats SET built_in = true WHERE name IN ('Standard', '3D', 'IMAX', '4D');

CREATE OR REPLACE FUNCTION keep_built_in_format() RETURNS trigger AS $$
BEGIN
    IF TG_OP = 'DELETE' OR NEW.name <> OLD.name THEN
        RAISE EXCEPTION 'the % format is built in', OLD.name USING ERRCODE = 'P0001';
    END IF;
    RETURN NEW;
END
$$ LANGUAGE plpgsql;

CREATE OR REPLACE TRIGGER keep_built_in_format
BEFORE UPDATE OF name OR DELETE ON event_formats
FOR EACH ROW WHEN (OLD.built_in)
EXECUTE FUNCTION keep_built_in_format();
