-- Seed tirzepatide MAINTENANCE dosing (28-day + 84-day) for LifeFile.
--
-- Gap: a patient already on a GLP-1 (intake glp1_use = true) prefills from the
-- 'maintenance' ladder, but tirz_injectable had ONLY 'titration' steps — so the
-- physician review showed "No eligible prescription". Values come verbatim from
-- docs/pharmacies/lifefile/working-source/Tirzepatide API Dosing (28 + 84-Day).md
-- ("Patients Already on a GLP-1 Who Want to Stay on the Same Dose" + the 28-day table):
-- 6 steady-dose options, single vial strength (22mg-4mg/mL MDV).
--
-- step_order: titration owns 0-5 (28-day) / 0 (84-day); the unique key is
-- (pharmacy, product, days_supply, step_order), so maintenance takes the next range:
--   28-day maintenance → step_order 6-11
--   84-day maintenance → step_order 1-6
-- ladder[0] (lowest step_order maintenance rung = 2.2mg) is the physician's default;
-- they step up to match the patient's current dose.

-- 28-day maintenance: one steady vial per monthly fill (lines '[]' → flat-column fallback).
INSERT INTO dosing_steps (product, pharmacy_id, step_order, kind, label, product_id, drug_name, strength, qty_ml, days_supply, sig, lines)
SELECT 'tirz_injectable', p.id, v.step_order, 'maintenance', v.label, '202355193', 'SE22-Tirzepatide/Pyridoxine', '22mg-4mg/mL MDV', v.qty_ml, 28, v.sig, '[]'::jsonb
FROM pharmacies p
CROSS JOIN (VALUES
    (6::int,  1::int, 'Maintenance 2.2mg'::varchar,  'Inject 2.2mg (10 units) subcutaneously weekly. Discard any remaining medication 28 days after vial puncture.'::text),
    (7,       1,      'Maintenance 4.4mg',           'Inject 4.4mg (20 units) subcutaneously weekly. Discard any remaining medication 28 days after vial puncture.'),
    (8,       2,      'Maintenance 6.6mg',           'Inject 6.6mg (30 units) subcutaneously weekly. Discard any remaining medication 28 days after vial puncture.'),
    (9,       2,      'Maintenance 8.8mg',           'Inject 8.8mg (40 units) subcutaneously weekly. Discard any remaining medication 28 days after vial puncture.'),
    (10,      2,      'Maintenance 11mg',            'Inject 11mg (50 units) subcutaneously weekly. Discard any remaining medication 28 days after vial puncture.'),
    (11,      3,      'Maintenance 13.2mg',          'Inject 13.2mg (60 units) subcutaneously weekly. Discard any remaining medication 28 days after vial puncture.')
) AS v(step_order, qty_ml, label, sig)
WHERE p.code = 'lifefile';

-- 84-day maintenance: the 3-month box = 3 IDENTICAL monthly vials (each punctured
-- <=28 days, FDA/USP), shipped together. lines carries the 3 vials.
INSERT INTO dosing_steps (product, pharmacy_id, step_order, kind, label, product_id, drug_name, strength, qty_ml, days_supply, sig, lines)
SELECT 'tirz_injectable', p.id, v.step_order, 'maintenance', v.label, '202355193', 'SE22-Tirzepatide/Pyridoxine', '22mg-4mg/mL MDV', v.qty_ml, 84, v.sig, v.lines::jsonb
FROM pharmacies p
CROSS JOIN (VALUES
    (1::int, 1::int, 'Maintenance 2.2mg'::varchar,  'Inject 2.2mg (10 units) subcutaneously weekly. Discard any remaining medication 28 days after vial puncture.'::text,
        '[{"label":"Month 1","product_id":"202355193","drug_name":"SE22-Tirzepatide/Pyridoxine","strength":"22mg-4mg/mL MDV","qty_ml":1,"days_supply":28,"sig":"Inject 2.2mg (10 units) subcutaneously weekly. Discard any remaining medication 28 days after vial puncture."},{"label":"Month 2","product_id":"202355193","drug_name":"SE22-Tirzepatide/Pyridoxine","strength":"22mg-4mg/mL MDV","qty_ml":1,"days_supply":28,"sig":"Inject 2.2mg (10 units) subcutaneously weekly. Discard any remaining medication 28 days after vial puncture."},{"label":"Month 3","product_id":"202355193","drug_name":"SE22-Tirzepatide/Pyridoxine","strength":"22mg-4mg/mL MDV","qty_ml":1,"days_supply":28,"sig":"Inject 2.2mg (10 units) subcutaneously weekly. Discard any remaining medication 28 days after vial puncture."}]'::text),
    (2, 1, 'Maintenance 4.4mg', 'Inject 4.4mg (20 units) subcutaneously weekly. Discard any remaining medication 28 days after vial puncture.',
        '[{"label":"Month 1","product_id":"202355193","drug_name":"SE22-Tirzepatide/Pyridoxine","strength":"22mg-4mg/mL MDV","qty_ml":1,"days_supply":28,"sig":"Inject 4.4mg (20 units) subcutaneously weekly. Discard any remaining medication 28 days after vial puncture."},{"label":"Month 2","product_id":"202355193","drug_name":"SE22-Tirzepatide/Pyridoxine","strength":"22mg-4mg/mL MDV","qty_ml":1,"days_supply":28,"sig":"Inject 4.4mg (20 units) subcutaneously weekly. Discard any remaining medication 28 days after vial puncture."},{"label":"Month 3","product_id":"202355193","drug_name":"SE22-Tirzepatide/Pyridoxine","strength":"22mg-4mg/mL MDV","qty_ml":1,"days_supply":28,"sig":"Inject 4.4mg (20 units) subcutaneously weekly. Discard any remaining medication 28 days after vial puncture."}]'),
    (3, 2, 'Maintenance 6.6mg', 'Inject 6.6mg (30 units) subcutaneously weekly. Discard any remaining medication 28 days after vial puncture.',
        '[{"label":"Month 1","product_id":"202355193","drug_name":"SE22-Tirzepatide/Pyridoxine","strength":"22mg-4mg/mL MDV","qty_ml":2,"days_supply":28,"sig":"Inject 6.6mg (30 units) subcutaneously weekly. Discard any remaining medication 28 days after vial puncture."},{"label":"Month 2","product_id":"202355193","drug_name":"SE22-Tirzepatide/Pyridoxine","strength":"22mg-4mg/mL MDV","qty_ml":2,"days_supply":28,"sig":"Inject 6.6mg (30 units) subcutaneously weekly. Discard any remaining medication 28 days after vial puncture."},{"label":"Month 3","product_id":"202355193","drug_name":"SE22-Tirzepatide/Pyridoxine","strength":"22mg-4mg/mL MDV","qty_ml":2,"days_supply":28,"sig":"Inject 6.6mg (30 units) subcutaneously weekly. Discard any remaining medication 28 days after vial puncture."}]'),
    (4, 2, 'Maintenance 8.8mg', 'Inject 8.8mg (40 units) subcutaneously weekly. Discard any remaining medication 28 days after vial puncture.',
        '[{"label":"Month 1","product_id":"202355193","drug_name":"SE22-Tirzepatide/Pyridoxine","strength":"22mg-4mg/mL MDV","qty_ml":2,"days_supply":28,"sig":"Inject 8.8mg (40 units) subcutaneously weekly. Discard any remaining medication 28 days after vial puncture."},{"label":"Month 2","product_id":"202355193","drug_name":"SE22-Tirzepatide/Pyridoxine","strength":"22mg-4mg/mL MDV","qty_ml":2,"days_supply":28,"sig":"Inject 8.8mg (40 units) subcutaneously weekly. Discard any remaining medication 28 days after vial puncture."},{"label":"Month 3","product_id":"202355193","drug_name":"SE22-Tirzepatide/Pyridoxine","strength":"22mg-4mg/mL MDV","qty_ml":2,"days_supply":28,"sig":"Inject 8.8mg (40 units) subcutaneously weekly. Discard any remaining medication 28 days after vial puncture."}]'),
    (5, 2, 'Maintenance 11mg', 'Inject 11mg (50 units) subcutaneously weekly. Discard any remaining medication 28 days after vial puncture.',
        '[{"label":"Month 1","product_id":"202355193","drug_name":"SE22-Tirzepatide/Pyridoxine","strength":"22mg-4mg/mL MDV","qty_ml":2,"days_supply":28,"sig":"Inject 11mg (50 units) subcutaneously weekly. Discard any remaining medication 28 days after vial puncture."},{"label":"Month 2","product_id":"202355193","drug_name":"SE22-Tirzepatide/Pyridoxine","strength":"22mg-4mg/mL MDV","qty_ml":2,"days_supply":28,"sig":"Inject 11mg (50 units) subcutaneously weekly. Discard any remaining medication 28 days after vial puncture."},{"label":"Month 3","product_id":"202355193","drug_name":"SE22-Tirzepatide/Pyridoxine","strength":"22mg-4mg/mL MDV","qty_ml":2,"days_supply":28,"sig":"Inject 11mg (50 units) subcutaneously weekly. Discard any remaining medication 28 days after vial puncture."}]'),
    (6, 3, 'Maintenance 13.2mg', 'Inject 13.2mg (60 units) subcutaneously weekly. Discard any remaining medication 28 days after vial puncture.',
        '[{"label":"Month 1","product_id":"202355193","drug_name":"SE22-Tirzepatide/Pyridoxine","strength":"22mg-4mg/mL MDV","qty_ml":3,"days_supply":28,"sig":"Inject 13.2mg (60 units) subcutaneously weekly. Discard any remaining medication 28 days after vial puncture."},{"label":"Month 2","product_id":"202355193","drug_name":"SE22-Tirzepatide/Pyridoxine","strength":"22mg-4mg/mL MDV","qty_ml":3,"days_supply":28,"sig":"Inject 13.2mg (60 units) subcutaneously weekly. Discard any remaining medication 28 days after vial puncture."},{"label":"Month 3","product_id":"202355193","drug_name":"SE22-Tirzepatide/Pyridoxine","strength":"22mg-4mg/mL MDV","qty_ml":3,"days_supply":28,"sig":"Inject 13.2mg (60 units) subcutaneously weekly. Discard any remaining medication 28 days after vial puncture."}]')
) AS v(step_order, qty_ml, label, sig, lines)
WHERE p.code = 'lifefile';
