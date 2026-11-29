-- Penalties module (docs/superpowers/specs/2026-11-29-penalties-module-design.md).

-- A module acting by itself (its service account) is named by its code.
ALTER TABLE audit_log ADD COLUMN actor_service TEXT;
