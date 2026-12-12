CREATE TABLE IF NOT EXISTS outbox (
    id text PRIMARY KEY,
    payload jsonb NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    published_at timestamptz
);

CREATE INDEX IF NOT EXISTS outbox_pending
    ON outbox (created_at)
    WHERE published_at IS NULL;

CREATE TABLE IF NOT EXISTS inbox (
    event_id text PRIMARY KEY,
    processed_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS accounts (
    user_id text PRIMARY KEY,
    balance bigint NOT NULL DEFAULT 0 CHECK (balance >= 0 AND balance <= 1000000000000)
);

CREATE TABLE IF NOT EXISTS topups (
    user_id text NOT NULL REFERENCES accounts(user_id),
    request_key text NOT NULL,
    amount bigint NOT NULL CHECK (amount > 0),
    PRIMARY KEY (user_id, request_key)
);

CREATE TABLE IF NOT EXISTS payments (
    order_id text PRIMARY KEY,
    user_id text NOT NULL,
    amount bigint NOT NULL CHECK (amount > 0),
    status text NOT NULL CHECK (status IN ('FINISHED', 'CANCELLED')),
    reason text NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now()
);
