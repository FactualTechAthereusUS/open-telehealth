-- The titration ladder: for a (pharmacy, product), the ordered dose steps the
-- physician's pre-fill draws from. step_order 0 is the lowest/starting dose.
-- Each row carries the LifeFile order values + the exact sig the physician signs.
--
-- Seeded via migration (NOT an editable admin panel) so the clinical directions
-- stay version-controlled and reviewed. LifeFile only for now; other pharmacies
-- have different vial sizes/doses and are added when confirmed. Values are LifeFile's
-- 28-day templates, still "Potential" pending their finalized sheet.

CREATE TABLE dosing_steps (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    product VARCHAR(30) NOT NULL,
    pharmacy_id UUID NOT NULL REFERENCES pharmacies(id) ON DELETE CASCADE,
    step_order INTEGER NOT NULL,
    label VARCHAR(40) NOT NULL,
    product_id VARCHAR(20) NOT NULL,
    drug_name VARCHAR(120) NOT NULL,
    strength VARCHAR(60) NOT NULL,
    qty_ml INTEGER NOT NULL,
    days_supply INTEGER NOT NULL,
    sig TEXT NOT NULL,
    status VARCHAR(20) NOT NULL DEFAULT 'active',

    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CONSTRAINT dosing_steps_product_check CHECK (product IN ('sema_injectable', 'tirz_injectable')),
    CONSTRAINT dosing_steps_status_check CHECK (status IN ('active', 'inactive')),
    CONSTRAINT dosing_steps_unique UNIQUE (pharmacy_id, product, step_order)
);

CREATE INDEX idx_dosing_steps_lookup ON dosing_steps(pharmacy_id, product, step_order);

CREATE TRIGGER trigger_dosing_steps_updated_at
    BEFORE UPDATE ON dosing_steps
    FOR EACH ROW
    EXECUTE FUNCTION update_updated_at_column();

-- LifeFile ladders (sema + tirz), 28-day templates.
INSERT INTO dosing_steps (product, pharmacy_id, step_order, label, product_id, drug_name, strength, qty_ml, days_supply, sig)
SELECT v.product, p.id, v.step_order, v.label, v.product_id, v.drug_name, v.strength, v.qty_ml, v.days_supply, v.sig
FROM pharmacies p, (VALUES
    ('sema_injectable', 0, 'Month 1',       '202468305', 'SE1.5-Semaglutide/Pyridoxine', '1.5mg-8mg/mL MDV', 1, 28, 'Weeks 1–4: Inject 0.21 mg (14 units) subcutaneously once weekly. Discard any remaining medication 28 days after vial puncture.'),
    ('sema_injectable', 1, 'Month 2',       '202468305', 'SE1.5-Semaglutide/Pyridoxine', '1.5mg-8mg/mL MDV', 2, 28, 'Weeks 5–8: Inject 0.42 mg (28 units) subcutaneously once weekly. Discard any remaining medication 28 days after vial puncture.'),
    ('sema_injectable', 2, 'Month 3',       '201234168', 'SE5-Semaglutide/Pyridoxine',   '5mg-8mg/mL MDV',   1, 28, 'Weeks 9-12: Inject 0.88 mg (18 units) subcutaneously once weekly. Discard any remaining medication 28 days after vial puncture.'),
    ('sema_injectable', 3, 'Maintenance 1', '201234168', 'SE5-Semaglutide/Pyridoxine',   '5mg-8mg/mL MDV',   2, 28, 'Weeks 13-16: Inject 1.5 mg (30 units) subcutaneously once weekly. Discard any remaining medication 28 days after vial puncture.'),
    ('sema_injectable', 4, 'Maintenance 2', '201234168', 'SE5-Semaglutide/Pyridoxine',   '5mg-8mg/mL MDV',   2, 28, 'Weeks 17 onwards: Inject 2.1mg (42 units) subcutaneously once weekly. Discard any remaining medication 28 days after vial puncture.'),
    ('sema_injectable', 5, 'Maintenance 3', '201234168', 'SE5-Semaglutide/Pyridoxine',   '5mg-8mg/mL MDV',   3, 28, 'Inject 2.65mg (53 units) subcutaneously once weekly. Discard any remaining medication 28 days after vial puncture.'),
    ('tirz_injectable', 0, 'Step 1', '202355193', 'SE22-Tirzepatide/Pyridoxine', '22mg-4mg/mL MDV', 1, 28, 'Inject 2.2mg (10 units) subcutaneously weekly. Discard any remaining medication 28 days after vial puncture.'),
    ('tirz_injectable', 1, 'Step 2', '202355193', 'SE22-Tirzepatide/Pyridoxine', '22mg-4mg/mL MDV', 1, 28, 'Inject 4.4mg (20 units) subcutaneously weekly. Discard any remaining medication 28 days after vial puncture.'),
    ('tirz_injectable', 2, 'Step 3', '202355193', 'SE22-Tirzepatide/Pyridoxine', '22mg-4mg/mL MDV', 2, 28, 'Inject 6.6mg (30 units) subcutaneously weekly. Discard any remaining medication 28 days after vial puncture.'),
    ('tirz_injectable', 3, 'Step 4', '202355193', 'SE22-Tirzepatide/Pyridoxine', '22mg-4mg/mL MDV', 2, 28, 'Inject 8.8mg (40 units) subcutaneously weekly. Discard any remaining medication 28 days after vial puncture.'),
    ('tirz_injectable', 4, 'Step 5', '202355193', 'SE22-Tirzepatide/Pyridoxine', '22mg-4mg/mL MDV', 2, 28, 'Inject 11mg (50 units) subcutaneously weekly. Discard any remaining medication 28 days after vial puncture.'),
    ('tirz_injectable', 5, 'Step 6', '202355193', 'SE22-Tirzepatide/Pyridoxine', '22mg-4mg/mL MDV', 3, 28, 'Inject 13.2mg (60 units) subcutaneously weekly. Discard any remaining medication 28 days after vial puncture.')
) AS v(product, step_order, label, product_id, drug_name, strength, qty_ml, days_supply, sig)
WHERE p.code = 'lifefile';
