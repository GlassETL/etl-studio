package store

import (
	"context"
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

type Connection struct {
	ID        string          `json:"id"`
	ProjectID string          `json:"project_id"`
	Type      string          `json:"type"`
	Name      string          `json:"name"`
	Config    json.RawMessage `json:"config"`
	HasSecret bool            `json:"has_secret"`
	CreatedAt time.Time       `json:"created_at"`
	UpdatedAt time.Time       `json:"updated_at"`
}

type Dataset struct {
	ID               string          `json:"id"`
	ProjectID        string          `json:"project_id"`
	Name             string          `json:"name"`
	Type             string          `json:"type"`
	ConnectionID     *string         `json:"connection_id"`
	ResourceSpec     json.RawMessage `json:"resource_spec"`
	CurrentVersionID *string         `json:"current_version_id"`
	OwnerID          string          `json:"owner_id"`
	CreatedAt        time.Time       `json:"created_at"`
	UpdatedAt        time.Time       `json:"updated_at"`
}

func (s *Store) CreateConnection(ctx context.Context, c *Connection) error {
	now := time.Now()
	if c.ID == "" {
		c.ID = uuid.NewString()
	}
	c.CreatedAt, c.UpdatedAt = now, now
	if len(c.Config) == 0 {
		c.Config = json.RawMessage("{}")
	}
	_, err := s.DB.ExecContext(ctx, `INSERT INTO connections (id, project_id, type, name, config_json, has_secret, created_at, updated_at) VALUES (?,?,?,?,?,?,?,?)`,
		c.ID, c.ProjectID, c.Type, c.Name, string(c.Config), boolToInt(c.HasSecret), c.CreatedAt, c.UpdatedAt)
	return err
}

func (s *Store) UpdateConnection(ctx context.Context, c *Connection) error {
	c.UpdatedAt = time.Now()
	_, err := s.DB.ExecContext(ctx, `UPDATE connections SET name=?, config_json=?, has_secret=?, updated_at=? WHERE id=?`,
		c.Name, string(c.Config), boolToInt(c.HasSecret), c.UpdatedAt, c.ID)
	return err
}

func (s *Store) Connection(ctx context.Context, id string) (*Connection, error) {
	var c Connection
	var secret int
	var cfg []byte
	err := s.DB.QueryRowContext(ctx, `SELECT id, project_id, type, name, config_json, has_secret, created_at, updated_at FROM connections WHERE id=?`, id).
		Scan(&c.ID, &c.ProjectID, &c.Type, &c.Name, &cfg, &secret, &c.CreatedAt, &c.UpdatedAt)
	if err != nil {
		return nil, err
	}
	c.Config = cfg
	c.HasSecret = secret != 0
	return &c, nil
}

func (s *Store) ListConnections(ctx context.Context, projectID string) ([]Connection, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT id, project_id, type, name, config_json, has_secret, created_at, updated_at FROM connections WHERE project_id=? ORDER BY updated_at DESC`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Connection{}
	for rows.Next() {
		var c Connection
		var secret int
		var cfg []byte
		if err := rows.Scan(&c.ID, &c.ProjectID, &c.Type, &c.Name, &cfg, &secret, &c.CreatedAt, &c.UpdatedAt); err != nil {
			return nil, err
		}
		c.Config = cfg
		c.HasSecret = secret != 0
		out = append(out, c)
	}
	return out, rows.Err()
}

func (s *Store) DeleteConnection(ctx context.Context, id string) error {
	_, err := s.DB.ExecContext(ctx, `DELETE FROM connections WHERE id=?`, id)
	return err
}

func (s *Store) CreateDataset(ctx context.Context, d *Dataset) error {
	now := time.Now()
	if d.ID == "" {
		d.ID = uuid.NewString()
	}
	d.CreatedAt, d.UpdatedAt = now, now
	if len(d.ResourceSpec) == 0 {
		d.ResourceSpec = json.RawMessage("{}")
	}
	_, err := s.DB.ExecContext(ctx, `INSERT INTO datasets (id, project_id, name, type, connection_id, resource_spec, current_version_id, owner_id, created_at, updated_at) VALUES (?,?,?,?,?,?,?,?,?,?)`,
		d.ID, d.ProjectID, d.Name, d.Type, d.ConnectionID, string(d.ResourceSpec), d.CurrentVersionID, d.OwnerID, d.CreatedAt, d.UpdatedAt)
	return err
}

func (s *Store) Dataset(ctx context.Context, id string) (*Dataset, error) {
	var d Dataset
	var spec []byte
	err := s.DB.QueryRowContext(ctx, `SELECT id, project_id, name, type, connection_id, resource_spec, current_version_id, owner_id, created_at, updated_at FROM datasets WHERE id=?`, id).
		Scan(&d.ID, &d.ProjectID, &d.Name, &d.Type, &d.ConnectionID, &spec, &d.CurrentVersionID, &d.OwnerID, &d.CreatedAt, &d.UpdatedAt)
	if err != nil {
		return nil, err
	}
	d.ResourceSpec = spec
	return &d, nil
}

func (s *Store) ListDatasets(ctx context.Context, projectID string) ([]Dataset, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT id, project_id, name, type, connection_id, resource_spec, current_version_id, owner_id, created_at, updated_at FROM datasets WHERE project_id=? ORDER BY updated_at DESC`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Dataset{}
	for rows.Next() {
		var d Dataset
		var spec []byte
		if err := rows.Scan(&d.ID, &d.ProjectID, &d.Name, &d.Type, &d.ConnectionID, &spec, &d.CurrentVersionID, &d.OwnerID, &d.CreatedAt, &d.UpdatedAt); err != nil {
			return nil, err
		}
		d.ResourceSpec = spec
		out = append(out, d)
	}
	return out, rows.Err()
}

func (s *Store) SaveDatasetSchema(ctx context.Context, datasetID string, schema json.RawMessage) (versionID string, err error) {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return "", err
	}
	defer func() { _ = tx.Rollback() }()
	var n int
	if err := tx.QueryRowContext(ctx, `SELECT IFNULL(MAX(version),0) FROM dataset_versions WHERE dataset_id=?`, datasetID).Scan(&n); err != nil {
		return "", err
	}
	id := uuid.NewString()
	if _, err := tx.ExecContext(ctx, `INSERT INTO dataset_versions (id, dataset_id, version, schema_json, status, created_at) VALUES (?,?,?,?,?,?)`,
		id, datasetID, n+1, string(schema), "ready", time.Now()); err != nil {
		return "", err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE datasets SET current_version_id=?, updated_at=? WHERE id=?`, id, time.Now(), datasetID); err != nil {
		return "", err
	}
	if err := tx.Commit(); err != nil {
		return "", err
	}
	return id, nil
}

func boolToInt(v bool) int {
	if v {
		return 1
	}
	return 0
}
