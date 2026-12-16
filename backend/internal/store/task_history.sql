CREATE TABLE IF NOT EXISTS task_versions (
 task_id text NOT NULL REFERENCES tasks(id) ON DELETE CASCADE,
 version bigint NOT NULL CHECK(version>0),
 recorded_at timestamptz NOT NULL,
 actor text NOT NULL,
 reason text NOT NULL,
 restored_from bigint,
 body jsonb NOT NULL,
 PRIMARY KEY(task_id,version)
);
CREATE TABLE IF NOT EXISTS task_document_history (
 task_id text NOT NULL REFERENCES tasks(id) ON DELETE CASCADE,
 file_id text NOT NULL,
 document jsonb NOT NULL,
 PRIMARY KEY(task_id,file_id)
);
CREATE OR REPLACE FUNCTION capture_task_version() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE who text; why text; source_version bigint;
BEGIN
 who := coalesce(nullif(current_setting('southern.actor',true),''),CASE WHEN TG_OP='INSERT' THEN NEW.mentor ELSE 'system' END);
 why := coalesce(nullif(current_setting('southern.reason',true),''),CASE WHEN TG_OP='INSERT' THEN 'Создано задание' ELSE 'Изменено задание' END);
 source_version := nullif(current_setting('southern.restore_from',true),'')::bigint;
 INSERT INTO task_versions(task_id,version,recorded_at,actor,reason,restored_from,body)
 VALUES(NEW.id,NEW.version,clock_timestamp(),who,why,source_version,NEW.body) ON CONFLICT DO NOTHING;
 INSERT INTO task_document_history(task_id,file_id,document)
 SELECT NEW.id,d->>'id',d FROM jsonb_array_elements(coalesce(nullif(NEW.body->'documents','null'::jsonb),'[]'::jsonb)) d
 ON CONFLICT DO NOTHING;
 RETURN NEW;
END $$;
CREATE OR REPLACE TRIGGER task_version_capture AFTER INSERT OR UPDATE OF body ON tasks
FOR EACH ROW EXECUTE FUNCTION capture_task_version();
-- Historical states were not recorded before this migration. Seed only real data.
INSERT INTO task_versions(task_id,version,recorded_at,actor,reason,body)
SELECT id,version,updated_at,'system','Начальное состояние при включении истории',body FROM tasks
ON CONFLICT DO NOTHING;
INSERT INTO task_document_history(task_id,file_id,document)
SELECT t.id,d->>'id',d FROM tasks t CROSS JOIN LATERAL jsonb_array_elements(coalesce(nullif(t.body->'documents','null'::jsonb),'[]'::jsonb)) d
ON CONFLICT DO NOTHING;
