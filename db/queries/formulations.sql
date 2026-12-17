-- name: ListFormulations :many
-- The catalog: each active formulation (a pharmacy's version of a product) with
-- its additive and SKU, ordered primary-first. The prescribing pre-fill groups
-- these by product into routing candidates.
SELECT f.product, p.code AS pharmacy, f.carrier, f.sku
FROM formulations f
JOIN pharmacies p ON p.id = f.pharmacy_id
WHERE f.status = 'active' AND p.status = 'active'
ORDER BY f.product, f.priority;
