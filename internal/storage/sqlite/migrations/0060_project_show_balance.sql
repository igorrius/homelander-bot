-- Projects: "Show the balance to residents" (collected − spent), per project. It takes effect only while the module's
-- settings allow it (balanceAllowed, off by default) and the project keeps both the collection and expenses.
-- Additive only.
ALTER TABLE projects ADD COLUMN show_balance INTEGER NOT NULL DEFAULT 0 CHECK (show_balance IN (0, 1));
