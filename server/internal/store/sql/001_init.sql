-- ETL Studio M7 metadata schema (MySQL 8.0)
CREATE TABLE IF NOT EXISTS users (
  id CHAR(36) NOT NULL,
  username VARCHAR(64) NOT NULL,
  password_hash VARCHAR(255) NOT NULL,
  created_at DATETIME(3) NOT NULL,
  PRIMARY KEY (id),
  UNIQUE KEY uk_users_username (username)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS sessions (
  token_hash CHAR(64) NOT NULL,
  user_id CHAR(36) NOT NULL,
  expires_at DATETIME(3) NOT NULL,
  created_at DATETIME(3) NOT NULL,
  PRIMARY KEY (token_hash),
  KEY idx_sessions_user (user_id),
  CONSTRAINT fk_sessions_user FOREIGN KEY (user_id) REFERENCES users (id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS projects (
  id CHAR(36) NOT NULL,
  name VARCHAR(128) NOT NULL,
  owner_id CHAR(36) NOT NULL,
  created_at DATETIME(3) NOT NULL,
  PRIMARY KEY (id),
  KEY idx_projects_owner (owner_id),
  CONSTRAINT fk_projects_owner FOREIGN KEY (owner_id) REFERENCES users (id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS project_members (
  project_id CHAR(36) NOT NULL,
  user_id CHAR(36) NOT NULL,
  role VARCHAR(16) NOT NULL,
  created_at DATETIME(3) NOT NULL,
  PRIMARY KEY (project_id, user_id),
  KEY idx_members_user (user_id),
  CONSTRAINT fk_members_project FOREIGN KEY (project_id) REFERENCES projects (id),
  CONSTRAINT fk_members_user FOREIGN KEY (user_id) REFERENCES users (id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS workflows (
  id CHAR(36) NOT NULL,
  project_id CHAR(36) NOT NULL,
  name VARCHAR(128) NOT NULL,
  draft_revision INT NOT NULL DEFAULT 1,
  published_version_id CHAR(36) NULL,
  created_at DATETIME(3) NOT NULL,
  updated_at DATETIME(3) NOT NULL,
  PRIMARY KEY (id),
  KEY idx_workflows_project (project_id),
  CONSTRAINT fk_workflows_project FOREIGN KEY (project_id) REFERENCES projects (id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS workflow_drafts (
  workflow_id CHAR(36) NOT NULL,
  revision INT NOT NULL,
  definition_json JSON NOT NULL,
  layout_json JSON NULL,
  updated_at DATETIME(3) NOT NULL,
  PRIMARY KEY (workflow_id),
  CONSTRAINT fk_drafts_workflow FOREIGN KEY (workflow_id) REFERENCES workflows (id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS workflow_versions (
  id CHAR(36) NOT NULL,
  workflow_id CHAR(36) NOT NULL,
  version INT NOT NULL,
  kind VARCHAR(16) NOT NULL,
  definition_json JSON NOT NULL,
  layout_json JSON NULL,
  hash CHAR(64) NOT NULL,
  created_at DATETIME(3) NOT NULL,
  PRIMARY KEY (id),
  UNIQUE KEY uk_workflow_version (workflow_id, version),
  KEY idx_versions_hash (workflow_id, hash),
  CONSTRAINT fk_versions_workflow FOREIGN KEY (workflow_id) REFERENCES workflows (id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS runs (
  id CHAR(36) NOT NULL,
  engine_run_id VARCHAR(64) NULL,
  workflow_id CHAR(36) NOT NULL,
  workflow_version_id CHAR(36) NOT NULL,
  parent_run_id CHAR(36) NULL,
  project_id CHAR(36) NOT NULL,
  status VARCHAR(32) NOT NULL,
  error TEXT NULL,
  idempotency_key VARCHAR(128) NULL,
  workspace_path VARCHAR(1024) NULL,
  started_at DATETIME(3) NULL,
  finished_at DATETIME(3) NULL,
  created_at DATETIME(3) NOT NULL,
  PRIMARY KEY (id),
  UNIQUE KEY uk_run_idem (workflow_id, idempotency_key),
  KEY idx_runs_project (project_id),
  KEY idx_runs_version (workflow_version_id),
  CONSTRAINT fk_runs_workflow FOREIGN KEY (workflow_id) REFERENCES workflows (id),
  CONSTRAINT fk_runs_version FOREIGN KEY (workflow_version_id) REFERENCES workflow_versions (id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS run_nodes (
  run_id CHAR(36) NOT NULL,
  node_id VARCHAR(64) NOT NULL,
  type VARCHAR(128) NULL,
  status VARCHAR(32) NOT NULL,
  row_count BIGINT NULL,
  error TEXT NULL,
  started_at DATETIME(3) NULL,
  finished_at DATETIME(3) NULL,
  PRIMARY KEY (run_id, node_id),
  CONSTRAINT fk_run_nodes_run FOREIGN KEY (run_id) REFERENCES runs (id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS run_artifacts (
  run_id CHAR(36) NOT NULL,
  node_id VARCHAR(64) NOT NULL,
  port VARCHAR(64) NOT NULL,
  uri VARCHAR(1024) NOT NULL,
  checksum VARCHAR(128) NULL,
  state VARCHAR(32) NOT NULL,
  size BIGINT NULL,
  row_count BIGINT NULL,
  schema_json JSON NULL,
  PRIMARY KEY (run_id, node_id, port),
  CONSTRAINT fk_run_artifacts_run FOREIGN KEY (run_id) REFERENCES runs (id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS run_events (
  run_id CHAR(36) NOT NULL,
  sequence BIGINT NOT NULL,
  payload JSON NOT NULL,
  created_at DATETIME(3) NOT NULL,
  PRIMARY KEY (run_id, sequence),
  CONSTRAINT fk_run_events_run FOREIGN KEY (run_id) REFERENCES runs (id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS project_files (
  project_id CHAR(36) NOT NULL,
  path VARCHAR(512) NOT NULL,
  size BIGINT NOT NULL,
  sha256 CHAR(64) NOT NULL,
  updated_at DATETIME(3) NOT NULL,
  PRIMARY KEY (project_id, path),
  CONSTRAINT fk_files_project FOREIGN KEY (project_id) REFERENCES projects (id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS audit_logs (
  id BIGINT NOT NULL AUTO_INCREMENT,
  actor_id CHAR(36) NULL,
  project_id CHAR(36) NULL,
  action VARCHAR(64) NOT NULL,
  resource_id VARCHAR(128) NULL,
  result VARCHAR(16) NOT NULL,
  request_id VARCHAR(64) NULL,
  created_at DATETIME(3) NOT NULL,
  PRIMARY KEY (id),
  KEY idx_audit_project (project_id, created_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
