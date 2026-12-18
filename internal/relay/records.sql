CREATE TABLE IF NOT EXISTS cude_installation (
    singleton boolean PRIMARY KEY DEFAULT true CHECK (singleton),
    organization text UNIQUE NOT NULL,
    format integer NOT NULL CHECK (format = 2)
);
CREATE TABLE IF NOT EXISTS cude_projects (
    organization text NOT NULL REFERENCES cude_installation(organization),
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
    organization text NOT NULL REFERENCES cude_installation(organization),
    id text NOT NULL,
    version bigint NOT NULL CHECK (version > 0),
    payload bytea NOT NULL,
    PRIMARY KEY (organization, id)
);
