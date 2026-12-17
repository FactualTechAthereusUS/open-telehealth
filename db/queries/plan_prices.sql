-- name: GetPlanPrice :one
-- The server-owned price for a (product, plan) — source of truth for the charge amount.
SELECT * FROM plan_prices
WHERE product = $1 AND plan = $2 AND active = true;

-- name: ListPlanPrices :many
-- All active prices, for the public checkout display (so what's shown == what's charged).
SELECT * FROM plan_prices
WHERE active = true
ORDER BY product, cycle_months;
