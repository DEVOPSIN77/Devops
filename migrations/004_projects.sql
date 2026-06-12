-- Projects table for user React+Express+PostgreSQL workspaces
CREATE TABLE IF NOT EXISTS projects (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id     UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    name        VARCHAR(128) NOT NULL,
    description TEXT DEFAULT '',
    status      VARCHAR(20) NOT NULL DEFAULT 'creating'
                CHECK (status IN ('creating', 'running', 'stopped', 'error')),
    port        INTEGER,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    deleted_at  TIMESTAMPTZ
);

CREATE INDEX IF NOT EXISTS idx_projects_user_id ON projects(user_id);
CREATE INDEX IF NOT EXISTS idx_projects_status ON projects(status);

-- Shared infrastructure table (node_modules, express ports, db schemas)
CREATE TABLE IF NOT EXISTS project_infra (
    id          SERIAL PRIMARY KEY,
    name        VARCHAR(64) NOT NULL UNIQUE,
    value       TEXT NOT NULL,
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

INSERT INTO project_infra (name, value) VALUES
    ('shared_node_modules_path', '/data/node_modules'),
    ('express_base_port', '3000'),
    ('shared_postgres_url', 'postgres://student:student@postgres:5432/student_projects?sslmode=disable')
ON CONFLICT (name) DO NOTHING;

-- Project schemas: each project gets its own PG schema
CREATE TABLE IF NOT EXISTS project_schemas (
    id          SERIAL PRIMARY KEY,
    project_id  UUID NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    schema_name VARCHAR(64) NOT NULL UNIQUE,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
