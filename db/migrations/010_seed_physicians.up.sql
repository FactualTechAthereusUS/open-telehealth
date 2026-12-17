-- DEMO DATA ONLY. Two fictional prescribers so the physician portal is usable
-- the moment you run the stack. Every NPI, DEA and license number below is
-- deliberately invalid and will fail any real credential check.
--
-- Both accounts use the password 'DemoPassw0rd!' with must_change_password = TRUE,
-- so the first login forces a real password to be set.
--
-- BEFORE YOU GO LIVE: delete this migration (and 018_seed_patients) or replace
-- the rows with your own verified prescribers. Never ship demo credentials to
-- production.

-- =============================================================================
-- Avery Stone, MD  (fictional)
-- =============================================================================
INSERT INTO users (email, password_hash, role, status, email_verified, must_change_password, auth_provider, first_name, last_name, phone)
VALUES ('avery.stone@example.com', '$2a$10$ZNImhc0xy.186soXjDoNNO74cO6l6eNQvE04g8ON0FfJRD3hXxjC.', 'physician', 'active', TRUE, TRUE, 'email', 'Avery', 'Stone', '5555550101');

INSERT INTO physicians (user_id, npi, dea, dea_exp, credentials)
VALUES ((SELECT id FROM users WHERE email = 'avery.stone@example.com'), '0000000001', 'XX0000001', '2030-12-31', 'MD');

INSERT INTO physician_licenses (physician_id, state, license_number, expires_at, status)
SELECT ph.id, v.state, v.lic, v.exp::date, 'active'
FROM physicians ph, (VALUES
    ('AZ','DEMO-AZ-0001','2030-12-31'), ('CA','DEMO-CA-0001','2030-12-31'),
    ('CO','DEMO-CO-0001','2030-12-31'), ('FL','DEMO-FL-0001','2030-12-31'),
    ('GA','DEMO-GA-0001','2030-12-31'), ('IL','DEMO-IL-0001','2030-12-31'),
    ('NY','DEMO-NY-0001','2030-12-31'), ('OH','DEMO-OH-0001','2030-12-31'),
    ('PA','DEMO-PA-0001','2030-12-31'), ('TX','DEMO-TX-0001','2030-12-31')
) AS v(state, lic, exp)
WHERE ph.npi = '0000000001';

-- =============================================================================
-- Robin Hale, DO  (fictional)
-- =============================================================================
INSERT INTO users (email, password_hash, role, status, email_verified, must_change_password, auth_provider, first_name, last_name, phone)
VALUES ('robin.hale@example.com', '$2a$10$ZNImhc0xy.186soXjDoNNO74cO6l6eNQvE04g8ON0FfJRD3hXxjC.', 'physician', 'active', TRUE, TRUE, 'email', 'Robin', 'Hale', '5555550102');

INSERT INTO physicians (user_id, npi, dea, dea_exp, credentials)
VALUES ((SELECT id FROM users WHERE email = 'robin.hale@example.com'), '0000000002', 'XX0000002', '2030-12-31', 'DO');

INSERT INTO physician_licenses (physician_id, state, license_number, expires_at, status)
SELECT ph.id, v.state, v.lic, v.exp::date, 'active'
FROM physicians ph, (VALUES
    ('AZ','DEMO-AZ-0002','2030-12-31'), ('CA','DEMO-CA-0002','2030-12-31'),
    ('FL','DEMO-FL-0002','2030-12-31'), ('NC','DEMO-NC-0002','2030-12-31'),
    ('NJ','DEMO-NJ-0002','2030-12-31'), ('NY','DEMO-NY-0002','2030-12-31'),
    ('TX','DEMO-TX-0002','2030-12-31'), ('WA','DEMO-WA-0002','2030-12-31')
) AS v(state, lic, exp)
WHERE ph.npi = '0000000002';
