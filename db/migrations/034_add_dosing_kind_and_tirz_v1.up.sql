-- Titration vs maintenance tag + V1 (per-month-vial) tirz 84-day ladder.
--
-- (1) `kind`: the prescribing pre-fill branches on the patient's intake `glp1_use` —
--     new to GLP-1 (false) → 'titration'; already on a GLP-1 (true) → 'maintenance'.
-- (2) Tirz 84-day was seeded as V2 (one consolidated line, 4 start options), which
--     breaks the FDA/USP 28-day puncture rule (one vial can't span 84 days). Reseed to
--     V1: ONE titration option that expands to 3 monthly vials (from Steps 1-3), matching
--     the sema 84-day structure.
--
-- NOTE: 84-day *maintenance* ladders (existing-patient) are NOT seeded here — that needs
-- confirmed per-month maintenance dosing (sema doc lists 5 options vs the 3 seeded 28-day
-- maintenance rows; maintenance sig wording pending). Until seeded, an existing-patient
-- 84-day case yields no suggestion (safe: never auto-titrates an existing patient).

ALTER TABLE dosing_steps ADD COLUMN kind VARCHAR(20) NOT NULL DEFAULT 'titration'
    CONSTRAINT dosing_steps_kind_check CHECK (kind IN ('titration', 'maintenance'));

-- Backfill: sema "Maintenance N" rows are maintenance; everything else stays titration.
UPDATE dosing_steps SET kind = 'maintenance' WHERE label LIKE 'Maintenance%';

-- (2) Reseed tirz 84-day V2 → V1: drop the 4 consolidated-line options.
DELETE FROM dosing_steps WHERE product = 'tirz_injectable' AND days_supply = 84;

-- Insert the tirz 84-day titration: one option expanding to 3 monthly vials (Steps 1-3).
INSERT INTO dosing_steps (product, pharmacy_id, step_order, kind, label, product_id, drug_name, strength, qty_ml, days_supply, sig, lines)
SELECT 'tirz_injectable', p.id, 0, 'titration', '84-Day Titration (New Patient)', '202355193', 'SE22-Tirzepatide/Pyridoxine', '22mg-4mg/mL MDV', 1, 84,
    'Inject 2.2mg (10 units) subcutaneously weekly. Discard any remaining medication 28 days after vial puncture.',
    '[{"label":"Month 1","product_id":"202355193","drug_name":"SE22-Tirzepatide/Pyridoxine","strength":"22mg-4mg/mL MDV","qty_ml":1,"days_supply":28,"sig":"Inject 2.2mg (10 units) subcutaneously weekly. Discard any remaining medication 28 days after vial puncture."},{"label":"Month 2","product_id":"202355193","drug_name":"SE22-Tirzepatide/Pyridoxine","strength":"22mg-4mg/mL MDV","qty_ml":1,"days_supply":28,"sig":"Inject 4.4mg (20 units) subcutaneously weekly. Discard any remaining medication 28 days after vial puncture."},{"label":"Month 3","product_id":"202355193","drug_name":"SE22-Tirzepatide/Pyridoxine","strength":"22mg-4mg/mL MDV","qty_ml":2,"days_supply":28,"sig":"Inject 6.6mg (30 units) subcutaneously weekly. Discard any remaining medication 28 days after vial puncture."}]'::jsonb
FROM pharmacies p WHERE p.code = 'lifefile';
