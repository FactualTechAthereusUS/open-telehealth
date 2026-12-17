-- Reverse: drop the kind column and restore the tirz 84-day V2 (4 consolidated options).
ALTER TABLE dosing_steps DROP CONSTRAINT IF EXISTS dosing_steps_kind_check;
ALTER TABLE dosing_steps DROP COLUMN IF EXISTS kind;

DELETE FROM dosing_steps WHERE product = 'tirz_injectable' AND days_supply = 84;

INSERT INTO dosing_steps (product, pharmacy_id, step_order, label, product_id, drug_name, strength, qty_ml, days_supply, sig, lines)
SELECT v.product, p.id, v.step_order, v.label, '202355193', 'SE22-Tirzepatide/Pyridoxine', '22mg-4mg/mL MDV', v.qty_ml, 84, v.sig, '[]'::jsonb
FROM pharmacies p, (VALUES
    ('tirz_injectable', 0, 'Option 1 (start 2.2 mg)', 4, 'Weeks 1–4: Inject 2.2 mg (10 units) subcutaneously weekly. Weeks 5–8: Inject 4.4 mg (20 units) subcutaneously weekly. Weeks 9–12: Inject 6.6 mg (30 units) subcutaneously weekly. Discard any remaining medication 28 days after vial puncture.'),
    ('tirz_injectable', 1, 'Option 2 (start 4.4 mg)', 5, 'Weeks 1–4: Inject 4.4 mg (20 units) subcutaneously weekly. Weeks 5–8: Inject 6.6 mg (30 units) subcutaneously weekly. Weeks 9–12: Inject 8.8 mg (40 units) subcutaneously weekly. Discard any remaining medication 28 days after vial puncture.'),
    ('tirz_injectable', 2, 'Option 3 (start 6.6 mg)', 6, 'Weeks 1–4: Inject 6.6 mg (30 units) subcutaneously weekly. Weeks 5–8: Inject 8.8 mg (40 units) subcutaneously weekly. Weeks 9–12: Inject 11 mg (50 units) subcutaneously weekly. Discard any remaining medication 28 days after vial puncture.'),
    ('tirz_injectable', 3, 'Option 4 (start 8.8 mg)', 6, 'Weeks 1–4: Inject 8.8 mg (40 units) subcutaneously weekly. Weeks 5–8: Inject 11 mg (50 units) subcutaneously weekly. Weeks 9–12: Inject 13.2 mg (60 units) subcutaneously weekly. Discard any remaining medication 28 days after vial puncture.')
) AS v(product, step_order, label, qty_ml, sig)
WHERE p.code = 'lifefile';
