ALTER TABLE notifications ADD COLUMN chat_message_id UUID REFERENCES messages(id) ON DELETE CASCADE;
CREATE INDEX notifications_chat_message_idx ON notifications(chat_message_id) WHERE chat_message_id IS NOT NULL;
ALTER TABLE push_subscriptions ADD COLUMN preview_chat BOOLEAN NOT NULL DEFAULT false;
