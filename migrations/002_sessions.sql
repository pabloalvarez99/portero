ALTER TABLE users ADD COLUMN IF NOT EXISTS password_hash TEXT;

CREATE TABLE IF NOT EXISTS sessions (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  user_id UUID REFERENCES users(id),
  token_hash TEXT NOT NULL UNIQUE,
  role TEXT NOT NULL,
  org_id UUID,
  expires_at TIMESTAMPTZ NOT NULL
);
