-- Deleting the users cascades to physicians and physician_licenses.
DELETE FROM users WHERE email IN (
    'avery.stone@example.com',
    'robin.hale@example.com'
);
