CREATE TABLE IF NOT EXISTS cude_installation (
    singleton boolean PRIMARY KEY DEFAULT true CHECK (singleton),
    organization text UNIQUE NOT NULL,
    format integer NOT NULL CHECK (format = 2)
);
-- The installation binds this database to its original Hub. All project
-- and dispatch keys below use an organization inside that installation.
CREATE TABLE IF NOT EXISTS cude_organizations (
    organization text PRIMARY KEY,
    installation text NOT NULL REFERENCES cude_installation(organization),
    descriptor bytea,
    CHECK (organization = installation OR descriptor IS NOT NULL)
);
INSERT INTO cude_organizations (organization, installation)
    SELECT organization, organization FROM cude_installation ON CONFLICT DO NOTHING;
CREATE TABLE IF NOT EXISTS cude_projects (
    organization text NOT NULL REFERENCES cude_organizations(organization),
    project text NOT NULL,
    machine text NOT NULL,
    local_id text NOT NULL,
    revision bigint NOT NULL DEFAULT 0 CHECK (revision >= 0),
    PRIMARY KEY (organization, project),
    UNIQUE (organization, local_id)
);
CREATE TABLE IF NOT EXISTS cude_slots (
    organization text NOT NULL,
    machine text NOT NULL,
    generation bigint NOT NULL CHECK (generation > 0),
    project text NOT NULL,
    task text NOT NULL,
    started_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    expires_at timestamptz NOT NULL,
    finished_at timestamptz,
    PRIMARY KEY (organization, machine),
    FOREIGN KEY (organization, project) REFERENCES cude_projects(organization, project)
);
CREATE TABLE IF NOT EXISTS cude_revisions (
    organization text NOT NULL,
    project text NOT NULL,
    revision bigint NOT NULL CHECK (revision > 0),
    checksum text NOT NULL,
    recorded_at timestamptz NOT NULL DEFAULT now(),
    summary bytea NOT NULL,
    snapshot bytea NOT NULL,
    scheduled boolean NOT NULL DEFAULT false,
    PRIMARY KEY (organization, project, revision),
    FOREIGN KEY (organization, project) REFERENCES cude_projects(organization, project)
);

-- One authenticated, encrypted document per job or policy. The row version
-- fences abandoned workers and makes updates conditional across Hub restarts.
CREATE TABLE IF NOT EXISTS cude_dispatch (
    organization text NOT NULL REFERENCES cude_organizations(organization),
    id text NOT NULL,
    version bigint NOT NULL CHECK (version > 0),
    payload bytea NOT NULL,
    PRIMARY KEY (organization, id)
);

-- Existing format 2 installations already own their default organization.
-- Replace the two legacy foreign keys in the same startup transaction.
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM pg_constraint WHERE conrelid = 'cude_projects'::regclass
               AND confrelid = 'cude_installation'::regclass) THEN
        ALTER TABLE cude_projects DROP CONSTRAINT cude_projects_organization_fkey,
            ADD FOREIGN KEY (organization) REFERENCES cude_organizations(organization);
    END IF;
    IF EXISTS (SELECT 1 FROM pg_constraint WHERE conrelid = 'cude_dispatch'::regclass
               AND confrelid = 'cude_installation'::regclass) THEN
        ALTER TABLE cude_dispatch DROP CONSTRAINT cude_dispatch_organization_fkey,
            ADD FOREIGN KEY (organization) REFERENCES cude_organizations(organization);
    END IF;
END $$;
