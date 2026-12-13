-- Where a seat is drawn: its column on the seat map, counting gaps such as aisles. Seats are numbered left to right in
-- each row without counting gaps, so once a row has an aisle a seat's number and column differ. Existing seats keep
-- their numbers, which tickets already show. Deferrable, so one statement can move a row's seats along.
ALTER TABLE seats ADD COLUMN col INT CHECK (col > 0);
UPDATE seats SET col = seat_number;
ALTER TABLE seats
    ALTER COLUMN col SET NOT NULL,
    ADD CONSTRAINT seats_room_id_row_label_col_key UNIQUE (room_id, row_label, col) DEFERRABLE;
