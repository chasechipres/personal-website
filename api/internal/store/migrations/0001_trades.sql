-- Every fill fine-print reports. idempotency_key is unique, so a retried request is stored once.
CREATE TABLE trades (
    id              bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    idempotency_key text        NOT NULL UNIQUE CHECK (length(idempotency_key) BETWEEN 1 AND 128),
    request_hash    bytea       NOT NULL CHECK (length(request_hash) = 32),
    instrument      text        NOT NULL,
    symbol          text        NOT NULL,
    asset           text        NOT NULL CHECK (asset IN ('stock', 'option')),
    side            text        NOT NULL CHECK (side IN ('buy', 'sell')),
    quantity        numeric(18, 6) NOT NULL CHECK (quantity > 0),
    price           numeric(18, 6) NOT NULL CHECK (price >= 0),
    multiplier      integer     NOT NULL CHECK (multiplier IN (1, 100)),
    filled_at       timestamptz NOT NULL,
    mode            text        NOT NULL CHECK (mode IN ('paper', 'live')),
    received_at     timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX trades_filled_at_idx ON trades (filled_at);
