-- Penalties phase 3 (docs/superpowers/specs/2026-11-29-penalties-phase-3-design.md):
-- appeals, and penalties annulled by an accepted appeal.
ALTER TABLE penalties ADD COLUMN annulled_at TEXT;
CREATE TABLE penalty_appeals (
  id INTEGER PRIMARY KEY,
  penalty_id INTEGER NOT NULL REFERENCES penalties(id) ON DELETE CASCADE,
  via TEXT NOT NULL CHECK (via IN ('telegram','cabinet')),
  state TEXT NOT NULL CHECK (state IN ('waiting','open','accepted','rejected','expired')),
  text TEXT NOT NULL DEFAULT '',
  waiting_until TEXT,
  answer TEXT NOT NULL DEFAULT '',
  decided_by INTEGER REFERENCES users(id),
  decided_at TEXT,
  created_at TEXT NOT NULL
) STRICT;
CREATE UNIQUE INDEX penalty_appeals_one ON penalty_appeals(penalty_id) WHERE state <> 'expired';
CREATE INDEX penalty_appeals_state ON penalty_appeals(state, created_at);
