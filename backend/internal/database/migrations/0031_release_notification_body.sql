-- Release notes need more space than ordinary action notifications.
ALTER TABLE notifications DROP CONSTRAINT notifications_body_check;
ALTER TABLE notifications ADD CONSTRAINT notifications_body_check CHECK (
  char_length(body) <= 200 OR
  (type='family' AND title='Famigo' AND family_id IS NULL AND char_length(body)<=5000)
);
