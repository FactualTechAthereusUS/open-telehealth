CREATE TABLE physicians (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL UNIQUE REFERENCES users(id) ON DELETE CASCADE,
    npi VARCHAR(20) NOT NULL,
    dea VARCHAR(20),
    dea_exp DATE,
    credentials VARCHAR(100),
    status VARCHAR(20) NOT NULL DEFAULT 'active',

    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CONSTRAINT physicians_npi_unique UNIQUE (npi),
    CONSTRAINT physicians_status_check CHECK (status IN ('active', 'inactive'))
);

CREATE INDEX idx_physicians_user_id ON physicians(user_id);

CREATE TRIGGER trigger_physicians_updated_at
    BEFORE UPDATE ON physicians
    FOR EACH ROW
    EXECUTE FUNCTION update_updated_at_column();

CREATE TABLE physician_licenses (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    physician_id UUID NOT NULL REFERENCES physicians(id) ON DELETE CASCADE,
    state VARCHAR(2) NOT NULL,
    license_number VARCHAR(50),
    expires_at DATE,
    status VARCHAR(20) NOT NULL DEFAULT 'active',

    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CONSTRAINT physician_licenses_physician_state_unique UNIQUE (physician_id, state),
    CONSTRAINT physician_licenses_status_check CHECK (status IN ('active', 'inactive', 'expired'))
);

CREATE INDEX idx_physician_licenses_physician_id ON physician_licenses(physician_id);
CREATE INDEX idx_physician_licenses_state ON physician_licenses(state);

CREATE TRIGGER trigger_physician_licenses_updated_at
    BEFORE UPDATE ON physician_licenses
    FOR EACH ROW
    EXECUTE FUNCTION update_updated_at_column();
