-- A cinema's hours on a date in its local time: that day's exception if it has one, else its weekly hours for the weekday.
-- No row, or a NULL opens, means closed. closes at or before opens means it closes after midnight.
CREATE OR REPLACE FUNCTION cinema_hours_on(p_cinema_id UUID, p_day DATE)
RETURNS TABLE (opens TIME, closes TIME, note TEXT)
LANGUAGE sql STABLE AS $$
    SELECT x.opens, x.closes, x.note FROM cinema_hour_exceptions x WHERE x.cinema_id = p_cinema_id AND x.day = p_day
    UNION ALL
    SELECT h.opens, h.closes, '' FROM cinema_hours h
    WHERE h.cinema_id = p_cinema_id AND h.weekday = extract(dow FROM p_day)
    AND NOT EXISTS (SELECT 1 FROM cinema_hour_exceptions x WHERE x.cinema_id = p_cinema_id AND x.day = p_day)
$$;
