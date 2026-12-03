CREATE TABLE IF NOT EXISTS connections (
  id CHAR(36) NOT NULL,
  project_id CHAR(36) NOT NULL,
  type VARCHAR(32) NOT NULL,
  name VARCHAR(128) NOT NULL,
  config_json JSON NOT NULL,
  has_secret TINYINT(1) NOT NULL DEFAULT 0,
  created_at DATETIME(3) NOT NULL,
  updated_at DATETIME(3) NOT NULL,
  PRIMARY KEY (id),
  KEY idx_connections_project (project_id),
  CONSTRAINT fk_connections_project FOREIGN KEY (project_id) REFERENCES projects (id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS datasets (
  id CHAR(36) NOT NULL,
  project_id CHAR(36) NOT NULL,
  name VARCHAR(128) NOT NULL,
  type VARCHAR(32) NOT NULL,
  connection_id CHAR(36) NULL,
  resource_spec JSON NOT NULL,
  current_version_id CHAR(36) NULL,
  owner_id CHAR(36) NOT NULL,
  created_at DATETIME(3) NOT NULL,
  updated_at DATETIME(3) NOT NULL,
  PRIMARY KEY (id),
  KEY idx_datasets_project (project_id),
  KEY idx_datasets_connection (connection_id),
  CONSTRAINT fk_datasets_project FOREIGN KEY (project_id) REFERENCES projects (id),
  CONSTRAINT fk_datasets_connection FOREIGN KEY (connection_id) REFERENCES connections (id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS dataset_versions (
  id CHAR(36) NOT NULL,
  dataset_id CHAR(36) NOT NULL,
  version INT NOT NULL,
  schema_json JSON NULL,
  storage_ref VARCHAR(1024) NULL,
  source_run_id CHAR(36) NULL,
  status VARCHAR(32) NOT NULL,
  created_at DATETIME(3) NOT NULL,
  PRIMARY KEY (id),
  UNIQUE KEY uk_dataset_version (dataset_id, version),
  CONSTRAINT fk_dataset_versions_dataset FOREIGN KEY (dataset_id) REFERENCES datasets (id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
