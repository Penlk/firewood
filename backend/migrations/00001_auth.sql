CREATE TABLE users (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    email text NOT NULL UNIQUE CHECK (email = lower(btrim(email))),
    role text NOT NULL DEFAULT 'customer' CHECK (role IN ('customer', 'admin')),
    password_hash bytea,
    provider text CHECK (provider IN ('yandex', 'vk')),
    provider_subject text,
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (provider, provider_subject),
    CHECK ((password_hash IS NOT NULL AND provider IS NULL AND provider_subject IS NULL)
        OR (password_hash IS NULL AND provider IS NOT NULL AND provider_subject IS NOT NULL AND role = 'customer'))
);

CREATE TABLE sessions (
    token_hash bytea PRIMARY KEY,
    user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    expires_at timestamptz NOT NULL
);
CREATE INDEX sessions_expiry ON sessions(expires_at);

CREATE TABLE auth_attempts (
    key_hash bytea PRIMARY KEY,
    attempts integer NOT NULL,
    expires_at timestamptz NOT NULL
);
CREATE INDEX auth_attempts_expiry ON auth_attempts(expires_at);

CREATE TABLE oauth_attempts (
    state_hash bytea PRIMARY KEY,
    browser_hash bytea NOT NULL,
    provider text NOT NULL,
    redirect_uri text NOT NULL,
    verifier text NOT NULL,
    expires_at timestamptz NOT NULL
);
CREATE INDEX oauth_attempts_expiry ON oauth_attempts(expires_at);

