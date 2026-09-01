CREATE EXTENSION IF NOT EXISTS citext;
CREATE EXTENSION IF NOT EXISTS pgcrypto;
CREATE EXTENSION IF NOT EXISTS btree_gist;

CREATE TABLE orgs (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  name TEXT NOT NULL,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE sites (
  id TEXT PRIMARY KEY,
  org_id UUID NOT NULL REFERENCES orgs(id),
  slug TEXT NOT NULL UNIQUE,
  name TEXT NOT NULL,
  timezone TEXT NOT NULL DEFAULT 'America/Santiago',
  CONSTRAINT tz_iana CHECK (timezone ~ '^[A-Za-z_]+/[A-Za-z_]+$')
);

CREATE TABLE units (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  org_id UUID NOT NULL REFERENCES orgs(id),
  site_id TEXT NOT NULL REFERENCES sites(id),
  directory_token UUID NOT NULL UNIQUE DEFAULT gen_random_uuid(),
  label TEXT NOT NULL,
  dnd BOOLEAN NOT NULL DEFAULT false
);

CREATE TABLE users (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  org_id UUID REFERENCES orgs(id),
  email CITEXT,
  role TEXT NOT NULL DEFAULT 'resident',
  totp_secret TEXT,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX users_email_org ON users (org_id, email) WHERE email IS NOT NULL;

CREATE TABLE passkeys (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  user_id UUID NOT NULL REFERENCES users(id),
  credential_id BYTEA NOT NULL UNIQUE,
  public_key BYTEA NOT NULL,
  sign_count BIGINT NOT NULL DEFAULT 0
);

CREATE TABLE webauthn_sessions (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  user_id UUID REFERENCES users(id),
  challenge BYTEA NOT NULL,
  expires_at TIMESTAMPTZ NOT NULL
);

CREATE TABLE oauth_clients (
  id TEXT PRIMARY KEY,
  org_id UUID REFERENCES orgs(id),
  secret_hash TEXT NOT NULL
);

CREATE TABLE occupancies (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  org_id UUID NOT NULL REFERENCES orgs(id),
  user_id UUID NOT NULL REFERENCES users(id),
  unit_id UUID NOT NULL REFERENCES units(id),
  valid TSTZRANGE NOT NULL,
  EXCLUDE USING gist (unit_id WITH =, valid WITH &&)
);

CREATE TABLE zones (
  code TEXT NOT NULL,
  site_id TEXT NOT NULL REFERENCES sites(id),
  org_id UUID NOT NULL,
  PRIMARY KEY (site_id, code)
);

CREATE TABLE doors (
  id TEXT PRIMARY KEY,
  org_id UUID NOT NULL,
  site_id TEXT NOT NULL REFERENCES sites(id),
  zone_code TEXT NOT NULL,
  class TEXT NOT NULL CHECK (class IN ('egress','perimeter','package','vehicle')),
  contact_faulted BOOLEAN NOT NULL DEFAULT false
);

CREATE TABLE gateways (
  id TEXT PRIMARY KEY,
  org_id UUID NOT NULL,
  site_id TEXT NOT NULL REFERENCES sites(id),
  role TEXT NOT NULL CHECK (role IN ('active','standby','inactive'))
);
CREATE UNIQUE INDEX gateways_one_active ON gateways (site_id) WHERE role = 'active';

CREATE TABLE life_safety_profiles (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  site_id TEXT NOT NULL UNIQUE REFERENCES sites(id),
  as_built_hash TEXT NOT NULL,
  sealed_at TIMESTAMPTZ,
  fail_mode_record JSONB NOT NULL DEFAULT '{}'
);

CREATE TABLE dual_control_approvals (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  site_id TEXT NOT NULL,
  profile_id UUID NOT NULL REFERENCES life_safety_profiles(id),
  actor_a UUID NOT NULL,
  actor_b UUID NOT NULL,
  approved_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE policy_snapshots (
  id BIGSERIAL PRIMARY KEY,
  org_id UUID NOT NULL,
  site_id TEXT NOT NULL,
  policy_version INT NOT NULL,
  body JSONB NOT NULL,
  jws TEXT NOT NULL,
  merkle_root TEXT NOT NULL
);

CREATE TABLE invites (
  jti TEXT PRIMARY KEY,
  org_id UUID NOT NULL,
  site_id TEXT NOT NULL,
  cls TEXT NOT NULL CHECK (cls IN ('visitor','courier')),
  doors TEXT[] NOT NULL,
  zn TEXT[] NOT NULL,
  nbf TIMESTAMPTZ NOT NULL,
  exp TIMESTAMPTZ NOT NULL,
  mu INT NOT NULL DEFAULT 1,
  revoked BOOLEAN NOT NULL DEFAULT false,
  opaque TEXT UNIQUE,
  host_user_id UUID REFERENCES users(id)
);

CREATE TABLE feature_flags (
  key TEXT PRIMARY KEY,
  enabled BOOLEAN NOT NULL DEFAULT false
);
INSERT INTO feature_flags (key, enabled) VALUES
  ('biometrics', false),
  ('pms_comunidadfeliz', false),
  ('pms_edifito', false),
  ('sip', false),
  ('elevator', false),
  ('billing_door_io', false);

CREATE TABLE access_events (
  id BIGSERIAL,
  org_id UUID NOT NULL,
  site_id TEXT NOT NULL,
  at TIMESTAMPTZ NOT NULL DEFAULT now(),
  kind TEXT NOT NULL,
  subject_pseudonym TEXT,
  door_id TEXT,
  jti TEXT,
  detail JSONB NOT NULL DEFAULT '{}'
) PARTITION BY RANGE (at);
CREATE TABLE access_events_default PARTITION OF access_events DEFAULT;

ALTER TABLE sites ENABLE ROW LEVEL SECURITY;
ALTER TABLE units ENABLE ROW LEVEL SECURITY;
ALTER TABLE invites ENABLE ROW LEVEL SECURITY;
ALTER TABLE doors ENABLE ROW LEVEL SECURITY;
ALTER TABLE occupancies ENABLE ROW LEVEL SECURITY;

-- App sets app.current_org; policies apply when set.
CREATE POLICY org_iso_sites ON sites USING (org_id::text = current_setting('app.current_org', true));
CREATE POLICY org_iso_units ON units USING (org_id::text = current_setting('app.current_org', true));
CREATE POLICY org_iso_invites ON invites USING (org_id::text = current_setting('app.current_org', true));
CREATE POLICY org_iso_doors ON doors USING (org_id::text = current_setting('app.current_org', true));
CREATE POLICY org_iso_occ ON occupancies USING (org_id::text = current_setting('app.current_org', true));
