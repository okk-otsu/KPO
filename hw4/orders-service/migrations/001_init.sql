CREATE TABLE IF NOT EXISTS outbox (
	id text PRIMARY KEY,
	payload jsonb NOT NULL,
	created_at timestamptz NOT NULL DEFAULT now(),
	published_at timestamptz
);
CREATE INDEX IF NOT EXISTS outbox_pending ON outbox (created_at)
WHERE published_at IS NULL;
CREATE TABLE IF NOT EXISTS inbox (
	event_id text PRIMARY KEY,
	processed_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE IF NOT EXISTS orders (
	id text PRIMARY KEY,
	user_id text NOT NULL,
	amount bigint NOT NULL CHECK (
		amount > 0
		AND amount <= 1000000000000
	),
	description text NOT NULL,
	status text NOT NULL DEFAULT 'NEW' CHECK (status IN ('NEW', 'FINISHED', 'CANCELLED')),
	reason text NOT NULL DEFAULT '',
	request_key text NOT NULL,
	created_at timestamptz NOT NULL DEFAULT now(),
	UNIQUE (user_id, request_key)
);
CREATE INDEX IF NOT EXISTS orders_user ON orders (user_id, created_at, id);