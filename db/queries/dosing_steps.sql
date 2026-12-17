-- name: ListDosingSteps :many
-- The titration ladders, ordered per (product, pharmacy) from the lowest rung up.
-- The prescribing pre-fill groups these into each pharmacy's dose menu.
SELECT ds.product, p.code AS pharmacy, ds.kind, ds.label, ds.product_id, ds.drug_name,
       ds.strength, ds.qty_ml, ds.days_supply, ds.sig, ds.lines
FROM dosing_steps ds
JOIN pharmacies p ON p.id = ds.pharmacy_id
WHERE ds.status = 'active' AND p.status = 'active'
ORDER BY ds.product, p.code, ds.days_supply, ds.step_order;
