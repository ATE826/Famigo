CREATE TABLE message_reactions (
 message_id UUID NOT NULL REFERENCES messages(id) ON DELETE CASCADE,
 user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
 emoji TEXT NOT NULL CHECK(emoji IN ('👍','❤️','😂','😮','😢','🙏','🔥','🎉')),
 PRIMARY KEY(message_id,user_id)
);
ALTER TABLE messages ADD COLUMN reaction_version BIGINT NOT NULL DEFAULT 0;
