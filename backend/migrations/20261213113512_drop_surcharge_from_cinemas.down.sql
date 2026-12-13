-- The folded-in surcharges stay in the cinemas' format prices.
ALTER TABLE cinemas ADD COLUMN IF NOT EXISTS surcharge_cents INT NOT NULL DEFAULT 0 CHECK (surcharge_cents >= 0);
