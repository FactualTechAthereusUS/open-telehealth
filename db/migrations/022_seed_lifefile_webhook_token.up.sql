-- Seeds a PLACEHOLDER webhook token for the pharmacy gateway.
--
-- How this works: the pharmacy calls your webhook with HTTP Basic auth. We never
-- store the raw password, only its SHA-256 hex. Auth passes when
-- SHA-256(presented password) equals token_hash.
--
-- The hash below is SHA-256('change-me-demo-webhook-token') and is PUBLIC.
-- Rotate it before you accept a single real webhook:
--
--   NEW_TOKEN=$(openssl rand -hex 32)
--   echo "give this to the pharmacy: $NEW_TOKEN"
--   printf '%s' "$NEW_TOKEN" | shasum -a 256   # put the hex in token_hash below
--
INSERT INTO pharmacy_webhook_tokens (pharmacy_id, pharmacy_code, environment, token_hash)
SELECT p.id, 'lifefile', 'production',
       '0f8f538407469ac8b56efe82f35ff0d3c5a28fa04ad869aeec0aa8136c0c753a'
FROM pharmacies p
WHERE p.code = 'lifefile';
