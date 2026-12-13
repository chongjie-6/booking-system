-- What a cinema charges for a format in place of the format's usual price, e.g. IMAX costs more in the city. A cinema
-- without a row for a format charges its usual price. Stripe's smallest charge in AUD is 50 cents.
CREATE TABLE IF NOT EXISTS cinema_format_prices (
    cinema_id   UUID NOT NULL REFERENCES cinemas (cinema_id) ON DELETE CASCADE,
    format_id   UUID NOT NULL REFERENCES event_formats (format_id) ON DELETE CASCADE,
    price_cents INT  NOT NULL CHECK (price_cents >= 50),
    PRIMARY KEY (cinema_id, format_id)
);
