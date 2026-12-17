-- pharmacy_orders: fulfillment / transmission record for an approved prescription.
-- Separate from prescriptions (clinical/legal record) so ops + raw audit payloads
-- live here. One order per prescription. Source of truth for what we sent the
-- pharmacy and the status it pushed back.
CREATE TABLE pharmacy_orders (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    prescription_id UUID NOT NULL UNIQUE REFERENCES prescriptions(id) ON DELETE CASCADE,
    pharmacy_code VARCHAR(30) NOT NULL,

    -- reference_id is what we send the pharmacy (our correlation id);
    -- external_order_id is the pharmacy's order id (from submit response / webhook).
    reference_id VARCHAR(100) NOT NULL,
    external_order_id VARCHAR(50),

    -- transmit_status = our send lifecycle; fulfillment_status = pharmacy lifecycle
    -- (normalized: scheduled | ready_for_fulfillment | fulfillment | final_verification | shipped | unknown).
    transmit_status VARCHAR(20) NOT NULL DEFAULT 'pending',
    fulfillment_status VARCHAR(30),
    tracking_number VARCHAR(100),

    transmit_attempts INT NOT NULL DEFAULT 0,
    last_error TEXT,

    -- Raw payloads kept for audit / debugging (never surfaced to patients).
    raw_request JSONB,
    raw_response JSONB,
    raw_last_status JSONB,

    transmitted_at TIMESTAMPTZ,
    shipped_at TIMESTAMPTZ,
    status_updated_at TIMESTAMPTZ,

    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CONSTRAINT pharmacy_orders_pharmacy_code_check CHECK (pharmacy_code IN ('lifefile', 'partner_b', 'partner_c')),
    CONSTRAINT pharmacy_orders_transmit_status_check CHECK (transmit_status IN ('pending', 'sent', 'failed'))
);

CREATE INDEX idx_pharmacy_orders_prescription_id ON pharmacy_orders(prescription_id);
CREATE INDEX idx_pharmacy_orders_reference_id ON pharmacy_orders(reference_id);
CREATE INDEX idx_pharmacy_orders_transmit_status ON pharmacy_orders(transmit_status);

CREATE TRIGGER trigger_pharmacy_orders_updated_at
    BEFORE UPDATE ON pharmacy_orders
    FOR EACH ROW
    EXECUTE FUNCTION update_updated_at_column();
