-- Login looks users up by exact email match; mixed-case stored emails
-- (e.g. from auto-capitalizing mobile keyboards) made valid logins fail as
-- "invalid credentials". The app now lowercases emails at the repository
-- boundary — this normalizes the rows that predate that.
UPDATE users SET email = LOWER(email) WHERE email <> LOWER(email);
