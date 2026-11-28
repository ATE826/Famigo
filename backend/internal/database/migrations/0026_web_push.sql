CREATE TABLE push_subscriptions (
 id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
 user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
 session_id UUID NOT NULL,
 endpoint_hash TEXT NOT NULL UNIQUE,
 endpoint TEXT NOT NULL,
 p256dh TEXT NOT NULL,
 auth TEXT NOT NULL,
 language TEXT NOT NULL DEFAULT 'ru',
 consent_version TEXT NOT NULL,
 consent_at TIMESTAMPTZ NOT NULL DEFAULT now(),
 created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX push_subscriptions_user ON push_subscriptions(user_id);
CREATE TABLE push_deliveries (
 notification_id UUID NOT NULL REFERENCES notifications(id) ON DELETE CASCADE,
 subscription_id UUID NOT NULL REFERENCES push_subscriptions(id) ON DELETE CASCADE,
 attempts INT NOT NULL DEFAULT 0,
 next_attempt TIMESTAMPTZ NOT NULL DEFAULT now(),
 finished_at TIMESTAMPTZ,
 PRIMARY KEY(notification_id,subscription_id)
);
CREATE INDEX push_deliveries_due ON push_deliveries(next_attempt) WHERE finished_at IS NULL;
CREATE FUNCTION enqueue_web_push() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 INSERT INTO push_deliveries(notification_id,subscription_id)
 SELECT NEW.id,id FROM push_subscriptions WHERE user_id=NEW.user_id;
 RETURN NEW;
END $$;
CREATE TRIGGER notification_web_push AFTER INSERT ON notifications FOR EACH ROW EXECUTE FUNCTION enqueue_web_push();
