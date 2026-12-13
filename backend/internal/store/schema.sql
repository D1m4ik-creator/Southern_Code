CREATE TABLE IF NOT EXISTS users (
    login text PRIMARY KEY,
    display_name text NOT NULL,
    role text NOT NULL CHECK (role IN ('mentor','trainee')),
    supervisor text REFERENCES users(login),
    password_hash bytea NOT NULL,
    CHECK ((role='mentor') = (supervisor IS NULL))
);
-- Upgrade installations created before administrator accounts.
ALTER TABLE users DROP CONSTRAINT IF EXISTS users_role_check,
                  DROP CONSTRAINT IF EXISTS users_check;
ALTER TABLE users ADD CONSTRAINT users_role_check CHECK (role IN ('admin','mentor','trainee')),
                  ADD CONSTRAINT users_check CHECK ((role='trainee') = (supervisor IS NOT NULL));
CREATE UNIQUE INDEX IF NOT EXISTS users_one_admin ON users(role) WHERE role='admin';

CREATE TABLE IF NOT EXISTS sessions (
    token_hash bytea PRIMARY KEY,
    login text NOT NULL REFERENCES users(login),
    expires_at timestamptz NOT NULL
);
CREATE INDEX IF NOT EXISTS sessions_expiry ON sessions(expires_at);

-- Browser JWT sessions use a separate table so upgrades preserve legacy rows.
-- Legacy bearer sessions above are no longer read by the application.
CREATE TABLE IF NOT EXISTS web_sessions (
    id text PRIMARY KEY,
    login text NOT NULL REFERENCES users(login) ON DELETE CASCADE,
    refresh_hash bytea NOT NULL CHECK (octet_length(refresh_hash) = 32),
    user_agent text NOT NULL,
    created_at timestamptz NOT NULL,
    expires_at timestamptz NOT NULL,
    CHECK (expires_at > created_at)
);
CREATE INDEX IF NOT EXISTS web_sessions_expiry ON web_sessions(expires_at);
CREATE INDEX IF NOT EXISTS web_sessions_login ON web_sessions(login,created_at DESC,id);

CREATE OR REPLACE FUNCTION revoke_changed_user_web_sessions() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    IF NEW.password_hash IS DISTINCT FROM OLD.password_hash
       OR NEW.role IS DISTINCT FROM OLD.role THEN
        DELETE FROM web_sessions WHERE login = NEW.login;
    END IF;
    RETURN NEW;
END;
$$;
DROP TRIGGER IF EXISTS users_revoke_web_sessions ON users;
CREATE TRIGGER users_revoke_web_sessions
AFTER UPDATE OF password_hash, role ON users
FOR EACH ROW EXECUTE FUNCTION revoke_changed_user_web_sessions();

CREATE TABLE IF NOT EXISTS templates (
    id text PRIMARY KEY,
    mentor text NOT NULL REFERENCES users(login),
    created_at timestamptz NOT NULL DEFAULT now(),
    body jsonb NOT NULL
);

-- A versioned assignment contains the four stages and all reviewed revisions.
-- Compare-and-swap updates prevent two reviewers from overwriting one another.
CREATE TABLE IF NOT EXISTS tasks (
    id text PRIMARY KEY,
    mentor text NOT NULL REFERENCES users(login),
    trainee text NOT NULL REFERENCES users(login),
    version bigint NOT NULL CHECK (version > 0),
    updated_at timestamptz NOT NULL,
    body jsonb NOT NULL,
    CHECK (mentor <> trainee)
);
CREATE INDEX IF NOT EXISTS tasks_mentor ON tasks(mentor,updated_at DESC,id);
CREATE INDEX IF NOT EXISTS tasks_trainee ON tasks(trainee,updated_at DESC,id);

CREATE TABLE IF NOT EXISTS learning_plans (
    trainee text PRIMARY KEY REFERENCES users(login),
    mentor text NOT NULL REFERENCES users(login),
    version bigint NOT NULL CHECK (version > 0),
    goal text NOT NULL,
    task_ids text[] NOT NULL
);

CREATE TABLE IF NOT EXISTS documents (
    id text PRIMARY KEY,
    task_id text NOT NULL REFERENCES tasks(id),
    content bytea NOT NULL
);
CREATE TABLE IF NOT EXISTS conversations (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    task_id text NOT NULL REFERENCES tasks(id),
    stage text NOT NULL,
    login text NOT NULL REFERENCES users(login),
    turn jsonb NOT NULL
);
CREATE INDEX IF NOT EXISTS conversations_scope ON conversations(task_id, stage, login, id DESC);

CREATE TABLE IF NOT EXISTS direct_messages (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    sender text NOT NULL REFERENCES users(login),
    recipient text NOT NULL REFERENCES users(login),
    body text NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    CHECK (sender <> recipient)
);
CREATE INDEX IF NOT EXISTS direct_messages_pair ON direct_messages(sender,recipient,id);

CREATE TABLE IF NOT EXISTS knowledge_articles (
    id text PRIMARY KEY,
    mentor text NOT NULL REFERENCES users(login),
    version bigint NOT NULL CHECK (version > 0),
    updated_at timestamptz NOT NULL,
    body jsonb NOT NULL
);
CREATE INDEX IF NOT EXISTS knowledge_articles_mentor ON knowledge_articles(mentor,updated_at DESC,id);

-- Personal MCP credentials are independent from browser sessions. Only their
-- SHA-256 digest is persisted, with at most one current credential per mentor.
CREATE TABLE IF NOT EXISTS mcp_tokens (
    login text PRIMARY KEY REFERENCES users(login) ON DELETE CASCADE,
    token_hash bytea NOT NULL UNIQUE CHECK (octet_length(token_hash) = 32),
    expires_at timestamptz NOT NULL
);

CREATE OR REPLACE FUNCTION revoke_changed_user_mcp_token() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    IF NEW.password_hash IS DISTINCT FROM OLD.password_hash
       OR NEW.role IS DISTINCT FROM OLD.role THEN
        DELETE FROM mcp_tokens WHERE login = NEW.login;
    END IF;
    RETURN NEW;
END;
$$;
DROP TRIGGER IF EXISTS users_revoke_mcp_token ON users;
CREATE TRIGGER users_revoke_mcp_token
AFTER UPDATE OF password_hash, role ON users
FOR EACH ROW EXECUTE FUNCTION revoke_changed_user_mcp_token();
