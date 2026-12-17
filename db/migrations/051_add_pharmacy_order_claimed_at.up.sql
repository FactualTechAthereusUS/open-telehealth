-- Outbox concurrency guard: claimed_at lets the transmitter atomically claim
-- pending orders (UPDATE ... FOR UPDATE SKIP LOCKED), so two backend instances
-- (e.g. a deploy overlap or a future scale-out) never grab and send the same
-- order twice. A claim older than the reclaim window is retried, so an order is
-- never stranded by a worker that crashed mid-send.
ALTER TABLE pharmacy_orders ADD COLUMN claimed_at TIMESTAMPTZ;
