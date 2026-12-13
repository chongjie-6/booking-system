-- A cinema's prices now come from its own format prices alone. Its surcharge is folded into them first, so no seat's
-- price changes: a price it already has goes up by the surcharge, and a cinema with one gets a price for every format.
UPDATE cinema_format_prices p SET price_cents = p.price_cents + c.surcharge_cents FROM cinemas c WHERE c.cinema_id = p.cinema_id;
INSERT INTO cinema_format_prices (cinema_id, format_id, price_cents)
SELECT c.cinema_id, f.format_id, f.base_price_cents + c.surcharge_cents
FROM cinemas c CROSS JOIN event_formats f
WHERE c.surcharge_cents > 0
ON CONFLICT (cinema_id, format_id) DO NOTHING;

ALTER TABLE cinemas DROP COLUMN surcharge_cents;
