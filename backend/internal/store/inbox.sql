CREATE TABLE IF NOT EXISTS task_notifications (
 id bigserial PRIMARY KEY,
 recipient text NOT NULL REFERENCES users(login),
 task_id text NOT NULL REFERENCES tasks(id) ON DELETE CASCADE,
 stage_id text NOT NULL,
 kind text NOT NULL,
 created_at timestamptz NOT NULL DEFAULT now(),
 read_at timestamptz
);
CREATE INDEX IF NOT EXISTS notifications_recipient ON task_notifications(recipient,id DESC);
ALTER TABLE task_notifications ADD COLUMN IF NOT EXISTS deadline_key text;
CREATE UNIQUE INDEX IF NOT EXISTS notifications_deadline ON task_notifications(recipient,task_id,deadline_key) WHERE deadline_key IS NOT NULL;

-- The event and the task change commit together, including assignments from other adapters.
CREATE OR REPLACE FUNCTION notify_task_changes() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
 stage jsonb;
 prior jsonb;
 recipient_login text;
 event_kind text;
BEGIN
 PERFORM pg_advisory_xact_lock(509843275);
 IF TG_OP='INSERT' THEN
   INSERT INTO task_notifications(recipient,task_id,stage_id,kind)
   VALUES(NEW.trainee,NEW.id,NEW.body->'stages'->0->>'id','assigned');
   RETURN NEW;
 END IF;
 IF OLD.mentor<>NEW.mentor THEN
   DELETE FROM task_notifications WHERE task_id=NEW.id AND recipient=OLD.mentor;
 END IF;
 IF nullif(current_setting('southern.restore_from',true),'') IS NOT NULL THEN
   INSERT INTO task_notifications(recipient,task_id,stage_id,kind)
   VALUES(NEW.trainee,NEW.id,coalesce((SELECT s->>'id' FROM jsonb_array_elements(NEW.body->'stages') s WHERE s->>'status'<>'accepted' LIMIT 1),NEW.body->'stages'->0->>'id'),'restored');
   RETURN NEW;
 END IF;
 FOR stage IN SELECT value FROM jsonb_array_elements(NEW.body->'stages') LOOP
   SELECT value INTO prior FROM jsonb_array_elements(OLD.body->'stages') WHERE value->>'id'=stage->>'id';
   event_kind := NULL;
   recipient_login := NEW.mentor;
   IF prior->>'status' IS DISTINCT FROM stage->>'status' THEN
     IF stage->>'status'='in_review' THEN
       event_kind := CASE WHEN jsonb_array_length(stage->'submissions')>1 THEN 'resubmitted' ELSE 'submitted' END;
     ELSIF stage->>'status' IN ('accepted','changes_requested') THEN
       event_kind := stage->>'status';
       recipient_login := NEW.trainee;
     END IF;
   ELSIF stage->>'help' IS NOT NULL AND prior->>'help' IS DISTINCT FROM stage->>'help' THEN
     event_kind := 'help';
   ELSIF jsonb_array_length(stage->'comments')>jsonb_array_length(prior->'comments') THEN
     event_kind := 'comment';
     IF stage->'comments'->-1->>'author'=NEW.mentor THEN recipient_login := NEW.trainee; END IF;
   END IF;
   IF event_kind IS NOT NULL THEN
     INSERT INTO task_notifications(recipient,task_id,stage_id,kind)
     VALUES(recipient_login,NEW.id,stage->>'id',event_kind);
   END IF;
 END LOOP;
 RETURN NEW;
END $$;
CREATE OR REPLACE TRIGGER task_inbox AFTER INSERT OR UPDATE OF body ON tasks
FOR EACH ROW EXECUTE FUNCTION notify_task_changes();
