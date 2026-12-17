-- Denormalize the physician's name onto the physicians row (copied from the
-- backing users row) so a physician's core metadata — name, NPI, DEA,
-- credentials — sits together, and read paths don't need a users lookup just for
-- the name. Name is still on users (the identity source of truth); the create
-- path writes both in sync. Added nullable (users names are nullable), backfilled
-- from the FK.

ALTER TABLE physicians
    ADD COLUMN first_name VARCHAR(50),
    ADD COLUMN last_name  VARCHAR(50);

UPDATE physicians ph
SET first_name = u.first_name,
    last_name  = u.last_name
FROM users u
WHERE u.id = ph.user_id;
