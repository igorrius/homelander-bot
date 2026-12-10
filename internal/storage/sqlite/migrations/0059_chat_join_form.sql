-- Guard Mode (#334): strangers who ask to join this chat get the registration form inside their join request.
ALTER TABLE chats ADD COLUMN join_form INTEGER NOT NULL DEFAULT 0;
