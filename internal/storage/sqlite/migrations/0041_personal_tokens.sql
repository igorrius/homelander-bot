-- Residents' personal tokens (#190): a service account row with the
-- resident it belongs to, for the external read API. Removing the user
-- removes their tokens.
ALTER TABLE service_accounts ADD COLUMN user_id INTEGER REFERENCES users(id) ON DELETE CASCADE;
CREATE INDEX service_accounts_user ON service_accounts(user_id) WHERE user_id IS NOT NULL;
