-- Add multi-tenant teams, memberships, invites, team-scoped posts, files, and user avatars.

CREATE TABLE IF NOT EXISTS teams (
  id TEXT PRIMARY KEY,
  name TEXT NOT NULL,
  slug TEXT NOT NULL UNIQUE,
  is_personal BOOLEAN NOT NULL DEFAULT FALSE,
  created_by TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_teams_created_by ON teams(created_by);

CREATE TABLE IF NOT EXISTS team_members (
  team_id TEXT NOT NULL REFERENCES teams(id) ON DELETE CASCADE,
  user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  role TEXT NOT NULL DEFAULT 'member' CHECK (role IN ('owner', 'admin', 'member')),
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  PRIMARY KEY (team_id, user_id)
);

CREATE INDEX IF NOT EXISTS idx_team_members_user_id ON team_members(user_id);

CREATE TABLE IF NOT EXISTS team_invites (
  id TEXT PRIMARY KEY,
  team_id TEXT NOT NULL REFERENCES teams(id) ON DELETE CASCADE,
  email TEXT NOT NULL,
  role TEXT NOT NULL DEFAULT 'member' CHECK (role IN ('owner', 'admin', 'member')),
  token_hash TEXT NOT NULL UNIQUE,
  invited_by TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  expires_at TIMESTAMPTZ NOT NULL,
  accepted_at TIMESTAMPTZ,
  revoked_at TIMESTAMPTZ,
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_team_invites_team_id ON team_invites(team_id);
CREATE INDEX IF NOT EXISTS idx_team_invites_email ON team_invites(email);

-- Backfill personal teams for existing users.
INSERT INTO teams (id, name, slug, is_personal, created_by, created_at, updated_at)
SELECT
  'personal-' || u.id,
  u.name || '''s Team',
  'personal-' || u.id,
  TRUE,
  u.id,
  NOW(),
  NOW()
FROM users u
WHERE NOT EXISTS (
  SELECT 1 FROM teams t WHERE t.created_by = u.id AND t.is_personal = TRUE
);

INSERT INTO team_members (team_id, user_id, role, created_at, updated_at)
SELECT
  t.id,
  t.created_by,
  'owner',
  NOW(),
  NOW()
FROM teams t
WHERE t.is_personal = TRUE
ON CONFLICT (team_id, user_id) DO NOTHING;

-- Add team_id to posts, backfill from each author's personal team, then enforce NOT NULL.
ALTER TABLE posts
  ADD COLUMN IF NOT EXISTS team_id TEXT REFERENCES teams(id) ON DELETE CASCADE;

UPDATE posts p
SET team_id = t.id
FROM teams t
WHERE t.created_by = p.author_id
  AND t.is_personal = TRUE
  AND p.team_id IS NULL;

ALTER TABLE posts
  ALTER COLUMN team_id SET NOT NULL;

CREATE INDEX IF NOT EXISTS idx_posts_team_id ON posts(team_id);

-- File uploads table and user avatar reference.
CREATE TABLE IF NOT EXISTS files (
  id TEXT PRIMARY KEY,
  team_id TEXT NOT NULL REFERENCES teams(id) ON DELETE CASCADE,
  owner_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  purpose TEXT NOT NULL,
  storage_key TEXT NOT NULL UNIQUE,
  content_type TEXT NOT NULL,
  size_bytes BIGINT NOT NULL,
  status TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'ready')),
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_files_team_status ON files(team_id, status);
CREATE INDEX IF NOT EXISTS idx_files_pending_created ON files(status, created_at) WHERE status = 'pending';

ALTER TABLE users
  ADD COLUMN IF NOT EXISTS avatar_file_id TEXT REFERENCES files(id) ON DELETE SET NULL;
