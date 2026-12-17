-- 84-day multi-line prescriptions.
--
-- A dose "option" can expand to N drug lines: sema Version 1 (two-vial) = 3 monthly
-- lines; tirz = 1 consolidated line. The `lines` JSONB is the authoritative ordered
-- array of drug lines; the flat columns remain the headline (first line) for
-- backward-compat. A dosing_steps row's `days_supply` is the BOX supply (28 monthly
-- / 84 multi-month) and selects which ladder the plan draws from. `lines` is only
-- populated when an option expands to more than one line; single-line options keep
-- '[]' and derive their one line from the flat columns.

ALTER TABLE prescriptions ADD COLUMN lines JSONB NOT NULL DEFAULT '[]';
ALTER TABLE dosing_steps  ADD COLUMN lines JSONB NOT NULL DEFAULT '[]';

-- The 28-day and 84-day ladders now coexist per (pharmacy, product); each restarts
-- step_order at 0, so days_supply joins the uniqueness key.
ALTER TABLE dosing_steps DROP CONSTRAINT dosing_steps_unique;
ALTER TABLE dosing_steps ADD CONSTRAINT dosing_steps_unique UNIQUE (pharmacy_id, product, days_supply, step_order);

-- 84-day ladders (LifeFile), the prescriber group confirmed.
--   Sema = Version 1 two-vial titration: ONE option that expands to 3 monthly lines.
--   Tirz = single consolidated line, 4 starting options (escalation lives in the sig).
INSERT INTO dosing_steps (product, pharmacy_id, step_order, label, product_id, drug_name, strength, qty_ml, days_supply, sig, lines)
SELECT v.product, p.id, v.step_order, v.label, v.product_id, v.drug_name, v.strength, v.qty_ml, v.days_supply, v.sig, v.lines::jsonb
FROM pharmacies p, (VALUES
    ('sema_injectable', 0, '84-Day Titration (New Patient)', '202468305', 'SE1.5-Semaglutide/Pyridoxine', '1.5mg-8mg/mL MDV', 1, 84,
     'Weeks 1–4: Inject 0.21 mg (14 units) subcutaneously once weekly. Discard any remaining medication 28 days after vial puncture.',
     '[{"label":"Month 1","product_id":"202468305","drug_name":"SE1.5-Semaglutide/Pyridoxine","strength":"1.5mg-8mg/mL MDV","qty_ml":1,"days_supply":28,"sig":"Weeks 1–4: Inject 0.21 mg (14 units) subcutaneously once weekly. Discard any remaining medication 28 days after vial puncture."},{"label":"Month 2","product_id":"202468305","drug_name":"SE1.5-Semaglutide/Pyridoxine","strength":"1.5mg-8mg/mL MDV","qty_ml":2,"days_supply":28,"sig":"Weeks 5–8: Inject 0.42 mg (28 units) subcutaneously once weekly. Discard any remaining medication 28 days after vial puncture."},{"label":"Month 3","product_id":"201234168","drug_name":"SE5-Semaglutide/Pyridoxine","strength":"5mg-8mg/mL MDV","qty_ml":1,"days_supply":28,"sig":"Weeks 9-12: Inject 0.88 mg (18 units) subcutaneously once weekly. Discard any remaining medication 28 days after vial puncture."}]'),
    ('tirz_injectable', 0, 'Option 1 (start 2.2 mg)', '202355193', 'SE22-Tirzepatide/Pyridoxine', '22mg-4mg/mL MDV', 4, 84,
     'Weeks 1–4: Inject 2.2 mg (10 units) subcutaneously weekly. Weeks 5–8: Inject 4.4 mg (20 units) subcutaneously weekly. Weeks 9–12: Inject 6.6 mg (30 units) subcutaneously weekly. Discard any remaining medication 28 days after vial puncture.', '[]'),
    ('tirz_injectable', 1, 'Option 2 (start 4.4 mg)', '202355193', 'SE22-Tirzepatide/Pyridoxine', '22mg-4mg/mL MDV', 5, 84,
     'Weeks 1–4: Inject 4.4 mg (20 units) subcutaneously weekly. Weeks 5–8: Inject 6.6 mg (30 units) subcutaneously weekly. Weeks 9–12: Inject 8.8 mg (40 units) subcutaneously weekly. Discard any remaining medication 28 days after vial puncture.', '[]'),
    ('tirz_injectable', 2, 'Option 3 (start 6.6 mg)', '202355193', 'SE22-Tirzepatide/Pyridoxine', '22mg-4mg/mL MDV', 6, 84,
     'Weeks 1–4: Inject 6.6 mg (30 units) subcutaneously weekly. Weeks 5–8: Inject 8.8 mg (40 units) subcutaneously weekly. Weeks 9–12: Inject 11 mg (50 units) subcutaneously weekly. Discard any remaining medication 28 days after vial puncture.', '[]'),
    ('tirz_injectable', 3, 'Option 4 (start 8.8 mg)', '202355193', 'SE22-Tirzepatide/Pyridoxine', '22mg-4mg/mL MDV', 6, 84,
     'Weeks 1–4: Inject 8.8 mg (40 units) subcutaneously weekly. Weeks 5–8: Inject 11 mg (50 units) subcutaneously weekly. Weeks 9–12: Inject 13.2 mg (60 units) subcutaneously weekly. Discard any remaining medication 28 days after vial puncture.', '[]')
) AS v(product, step_order, label, product_id, drug_name, strength, qty_ml, days_supply, sig, lines)
WHERE p.code = 'lifefile';
