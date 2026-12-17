-- Catalog: which pharmacy makes which product, and with which additive. One row
-- per formulation (a pharmacy's version of a product). The prescribing resolver
-- reads this (plus coverage) to pick the filling pharmacy for a patient's state.
--
-- Priority orders the candidates: lower = tried first (0 = primary). Only LifeFile
-- is seeded today; Partner B / Partner C backups are added when their formulation and
-- additive are confirmed.

CREATE TABLE formulations (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    product VARCHAR(30) NOT NULL,
    pharmacy_id UUID NOT NULL REFERENCES pharmacies(id) ON DELETE CASCADE,
    carrier VARCHAR(30) NOT NULL,
    sku VARCHAR(120) NOT NULL,
    priority INTEGER NOT NULL DEFAULT 0,
    status VARCHAR(20) NOT NULL DEFAULT 'active',

    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CONSTRAINT formulations_product_check CHECK (product IN ('sema_injectable', 'tirz_injectable')),
    CONSTRAINT formulations_carrier_check CHECK (carrier IN ('pyridoxine_b6', 'glycine', 'niacinamide')),
    CONSTRAINT formulations_status_check CHECK (status IN ('active', 'inactive')),
    CONSTRAINT formulations_product_pharmacy_unique UNIQUE (product, pharmacy_id)
);

CREATE INDEX idx_formulations_product ON formulations(product);

CREATE TRIGGER trigger_formulations_updated_at
    BEFORE UPDATE ON formulations
    FOR EACH ROW
    EXECUTE FUNCTION update_updated_at_column();

-- Seed: LifeFile ONLY (primary). Partner B (sema backup) and Partner C (tirz backup)
-- are intentionally left out until their formulation/additive is confirmed.
INSERT INTO formulations (product, pharmacy_id, carrier, sku, priority)
SELECT v.product, p.id, v.carrier, v.sku, v.priority
FROM pharmacies p, (VALUES
    ('sema_injectable', 'pyridoxine_b6', 'Semaglutide/Pyridoxine B6 1.5mg-8mg/mL injectable', 0),
    ('tirz_injectable', 'pyridoxine_b6', 'Tirzepatide/Pyridoxine B6 22mg-4mg/mL injectable', 0)
) AS v(product, carrier, sku, priority)
WHERE p.code = 'lifefile';
