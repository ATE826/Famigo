ALTER TABLE push_deliveries ADD COLUMN last_status INT NOT NULL DEFAULT 0;
ALTER TABLE notifications DROP CONSTRAINT notifications_type_check;
ALTER TABLE notifications ADD CONSTRAINT notifications_type_check
CHECK (type IN ('budget','calendar','fridge','chat','family','push_test'));
