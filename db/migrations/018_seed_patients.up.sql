-- DEMO DATA ONLY. Seeds two fictional patient accounts so the patient portal
-- login works end-to-end out of the box (there is no public patient signup UI;
-- patients are created by the intake flow).
--
-- Both use the password 'DemoPassw0rd!' with must_change_password = FALSE, so
-- they log straight in.
--
-- BEFORE YOU GO LIVE: delete this migration. Never ship demo credentials to
-- production.

INSERT INTO users (email, password_hash, role, status, email_verified, must_change_password, auth_provider, first_name, last_name, phone)
VALUES
  ('patient@example.com', '$2a$10$ZNImhc0xy.186soXjDoNNO74cO6l6eNQvE04g8ON0FfJRD3hXxjC.', 'patient', 'active', TRUE, FALSE, 'email', 'Jordan', 'Avery', '5555550148'),
  ('dana@example.com',    '$2a$10$ZNImhc0xy.186soXjDoNNO74cO6l6eNQvE04g8ON0FfJRD3hXxjC.', 'patient', 'active', TRUE, FALSE, 'email', 'Dana',   'Lee',   '5555550172');
