ALTER TABLE runs
  ADD COLUMN lease_owner VARCHAR(64) NULL,
  ADD COLUMN lease_until DATETIME(3) NULL,
  ADD COLUMN trigger_source VARCHAR(32) NOT NULL DEFAULT 'manual',
  ADD COLUMN schedule_id CHAR(36) NULL,
  ADD COLUMN scheduled_slot VARCHAR(64) NULL;

CREATE TABLE IF NOT EXISTS schedules (
  id CHAR(36) NOT NULL PRIMARY KEY,
  project_id CHAR(36) NOT NULL,
  workflow_id CHAR(36) NOT NULL,
  name VARCHAR(200) NOT NULL,
  cron_expr VARCHAR(128) NOT NULL,
  timezone VARCHAR(64) NOT NULL DEFAULT 'Asia/Shanghai',
  enabled TINYINT NOT NULL DEFAULT 1,
  version_policy VARCHAR(32) NOT NULL DEFAULT 'published',
  misfire_policy VARCHAR(32) NOT NULL DEFAULT 'skip',
  overlap_policy VARCHAR(32) NOT NULL DEFAULT 'skip',
  concurrency_limit INT NOT NULL DEFAULT 1,
  timeout_seconds INT NOT NULL DEFAULT 0,
  next_run_at DATETIME(3) NULL,
  last_slot VARCHAR(64) NULL,
  last_skip_reason VARCHAR(255) NULL,
  created_at DATETIME(3) NOT NULL,
  updated_at DATETIME(3) NOT NULL,
  INDEX idx_sched_project (project_id),
  INDEX idx_sched_due (enabled, next_run_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS schedule_dependencies (
  id CHAR(36) NOT NULL PRIMARY KEY,
  schedule_id CHAR(36) NOT NULL,
  depends_on_type VARCHAR(32) NOT NULL,
  depends_on_id CHAR(36) NOT NULL,
  created_at DATETIME(3) NOT NULL,
  UNIQUE KEY uniq_sched_dep (schedule_id, depends_on_type, depends_on_id),
  INDEX idx_dep_target (depends_on_type, depends_on_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
