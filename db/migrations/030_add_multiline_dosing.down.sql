DELETE FROM dosing_steps WHERE days_supply = 84;

ALTER TABLE dosing_steps DROP CONSTRAINT dosing_steps_unique;
ALTER TABLE dosing_steps ADD CONSTRAINT dosing_steps_unique UNIQUE (pharmacy_id, product, step_order);

ALTER TABLE dosing_steps  DROP COLUMN lines;
ALTER TABLE prescriptions DROP COLUMN lines;
