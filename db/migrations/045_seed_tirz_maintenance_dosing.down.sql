-- Remove the seeded tirzepatide maintenance dosing steps.
DELETE FROM dosing_steps WHERE product = 'tirz_injectable' AND kind = 'maintenance';
