ALTER TABLE dataset_versions
  ADD COLUMN source_node_id VARCHAR(128) NULL AFTER source_run_id,
  ADD COLUMN source_port VARCHAR(64) NULL AFTER source_node_id,
  ADD COLUMN checksum VARCHAR(128) NULL,
  ADD COLUMN row_count BIGINT NULL,
  ADD COLUMN error TEXT NULL,
  ADD COLUMN protected TINYINT(1) NOT NULL DEFAULT 0;

CREATE TABLE IF NOT EXISTS dataset_bindings (
  id CHAR(36) NOT NULL,
  project_id CHAR(36) NOT NULL,
  workflow_id CHAR(36) NOT NULL,
  dataset_id CHAR(36) NOT NULL,
  mode VARCHAR(16) NOT NULL,
  fixed_version_id CHAR(36) NULL,
  last_resolved_version_id CHAR(36) NULL,
  created_at DATETIME(3) NOT NULL,
  updated_at DATETIME(3) NOT NULL,
  PRIMARY KEY (id),
  UNIQUE KEY uk_binding_wf_ds (workflow_id, dataset_id),
  KEY idx_binding_dataset (dataset_id),
  CONSTRAINT fk_binding_workflow FOREIGN KEY (workflow_id) REFERENCES workflows (id),
  CONSTRAINT fk_binding_dataset FOREIGN KEY (dataset_id) REFERENCES datasets (id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS run_inputs (
  run_id CHAR(36) NOT NULL,
  dataset_id CHAR(36) NOT NULL,
  mode VARCHAR(16) NOT NULL,
  requested_version_id CHAR(36) NULL,
  resolved_version_id CHAR(36) NOT NULL,
  resolved_at DATETIME(3) NOT NULL,
  PRIMARY KEY (run_id, dataset_id),
  CONSTRAINT fk_run_inputs_run FOREIGN KEY (run_id) REFERENCES runs (id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS prune_plans (
  id CHAR(36) NOT NULL,
  project_id CHAR(36) NOT NULL,
  created_by CHAR(36) NOT NULL,
  plan_json JSON NOT NULL,
  applied TINYINT(1) NOT NULL DEFAULT 0,
  created_at DATETIME(3) NOT NULL,
  applied_at DATETIME(3) NULL,
  PRIMARY KEY (id),
  KEY idx_prune_project (project_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
