CREATE TABLE hidden_chat_media (
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    message_id UUID NOT NULL REFERENCES messages(id) ON DELETE CASCADE,
    media_id UUID NOT NULL REFERENCES chat_media(id) ON DELETE CASCADE,
    PRIMARY KEY (user_id, media_id)
);
CREATE INDEX hidden_chat_media_message ON hidden_chat_media(message_id);
