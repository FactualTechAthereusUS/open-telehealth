-- Per-pharmacy rulebook: the operational policies that drive Rx generation and the
-- box/refill cadence. These differ by pharmacy (503A vs 503B lanes, per-state refill
-- rules, FDA copy caps), so LifeFile's "no refills / new Rx per box / one box at a
-- time" is stored here as ITS policy rather than hardcoded in the shared case flow.
-- A refill-friendly pharmacy is then a config row, not a code change.
CREATE TABLE pharmacy_policies (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    pharmacy_id UUID NOT NULL UNIQUE REFERENCES pharmacies(id) ON DELETE CASCADE,
    -- false = a new e-signed Rx is required for every box (LifeFile); true = the
    -- pharmacy honors standing refills on one Rx.
    honors_refills BOOLEAN NOT NULL DEFAULT FALSE,
    -- unopened shelf life; how far ahead we can ship → the box size (90 → 3-month box).
    sealed_bud_days INTEGER NOT NULL,
    -- in-use limit once a vial is punctured; forces per-month vials inside a multi-month box.
    puncture_bud_days INTEGER NOT NULL DEFAULT 28,
    -- FDA "essentially-a-copy" cap on compounded prescriptions per compounder per month (0 = n/a).
    max_rx_per_month INTEGER NOT NULL DEFAULT 0,

    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CONSTRAINT pharmacy_policies_sealed_bud_check CHECK (sealed_bud_days > 0),
    CONSTRAINT pharmacy_policies_puncture_bud_check CHECK (puncture_bud_days > 0),
    CONSTRAINT pharmacy_policies_max_rx_check CHECK (max_rx_per_month >= 0)
);

CREATE TRIGGER trigger_pharmacy_policies_updated_at
    BEFORE UPDATE ON pharmacy_policies
    FOR EACH ROW
    EXECUTE FUNCTION update_updated_at_column();

-- LifeFile: no refills (fresh e-signed Rx per box), 90-day sealed BUD (3-month box),
-- 28-day in-use puncture limit, FDA <=4 compounded copies/compounder/month.
-- Partner B / Partner C policies are seeded when their integrations are confirmed.
INSERT INTO pharmacy_policies (pharmacy_id, honors_refills, sealed_bud_days, puncture_bud_days, max_rx_per_month)
SELECT id, FALSE, 90, 28, 4 FROM pharmacies WHERE code = 'lifefile';
