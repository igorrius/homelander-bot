-- People who moved out may come back (#396): the account remembers that it was closed because the person moved
-- out, not blocked, so they can apply again on the same account.
ALTER TABLE users ADD COLUMN moved_out_at TEXT;
