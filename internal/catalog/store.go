package catalog

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"instrument-workbench/internal/workflow"
	_ "modernc.org/sqlite"
)

type Store struct {
	db *sql.DB
}

type ProjectTitle struct {
	ID    string `json:"id"`
	Title string `json:"title"`
}

func Open(path string) (*Store, error) {
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	_, err = db.Exec(`
		PRAGMA busy_timeout = 5000;
		CREATE TABLE IF NOT EXISTS templates (
			id TEXT NOT NULL, version INTEGER NOT NULL, document TEXT NOT NULL,
			PRIMARY KEY (id, version)
		);
		CREATE TABLE IF NOT EXISTS projects (
			id TEXT PRIMARY KEY, title TEXT NOT NULL, document TEXT NOT NULL
		);
		CREATE TABLE IF NOT EXISTS csv_profiles (
			name TEXT COLLATE NOCASE PRIMARY KEY, document TEXT NOT NULL
		);
	`)
	if err != nil {
		_ = db.Close()
		return nil, err
	}
	return &Store{db: db}, nil
}

func (s *Store) Close() error { return s.db.Close() }

func (s *Store) Templates(ctx context.Context) ([]workflow.Template, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT t.document FROM templates t
		JOIN (SELECT id, MAX(version) AS version FROM templates GROUP BY id) latest
		ON t.id = latest.id AND t.version = latest.version ORDER BY t.rowid
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	templates := workflow.Builtins()
	for rows.Next() {
		var raw string
		var item workflow.Template
		if err := rows.Scan(&raw); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(raw), &item); err != nil {
			return nil, err
		}
		templates = append(templates, item)
	}
	return templates, rows.Err()
}

func (s *Store) SaveTemplate(ctx context.Context, item workflow.Template) error {
	if err := workflow.ValidatePython(item); err != nil {
		return err
	}
	for _, builtin := range workflow.Builtins() {
		if item.ID == builtin.ID {
			return errors.New("идентификатор зарезервирован встроенным блоком")
		}
	}
	if item.Inputs == nil {
		item.Inputs = []string{}
	}
	if item.Defaults == nil {
		item.Defaults = map[string]string{}
	}
	document, err := json.Marshal(item)
	if err != nil {
		return err
	}
	result, err := s.db.ExecContext(ctx, `
		INSERT INTO templates (id, version, document)
		SELECT ?, ?, ? WHERE ? = (SELECT COALESCE(MAX(version), 0) + 1 FROM templates WHERE id = ?)
	`, item.ID, item.Version, string(document), item.Version, item.ID)
	if err != nil {
		return err
	}
	count, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if count != 1 {
		return errors.New("версия блока устарела. Откройте актуальный шаблон из банка.")
	}
	return nil
}

func (s *Store) Template(ctx context.Context, id string, version int) (workflow.Template, error) {
	for _, item := range workflow.Builtins() {
		if id == item.ID && version == item.Version {
			return item, nil
		}
	}
	var document string
	var item workflow.Template
	err := s.db.QueryRowContext(ctx, "SELECT document FROM templates WHERE id = ? AND version = ?", id, version).Scan(&document)
	if errors.Is(err, sql.ErrNoRows) {
		return item, fmt.Errorf("версия %d шаблона «%s» не найдена", version, id)
	}
	if err != nil {
		return item, err
	}
	err = json.Unmarshal([]byte(document), &item)
	return item, err
}

func (s *Store) Projects(ctx context.Context) ([]ProjectTitle, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT id, title FROM projects ORDER BY title, id")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	projects := []ProjectTitle{}
	for rows.Next() {
		var item ProjectTitle
		if err := rows.Scan(&item.ID, &item.Title); err != nil {
			return nil, err
		}
		projects = append(projects, item)
	}
	return projects, rows.Err()
}

func (s *Store) Project(ctx context.Context, id string) (json.RawMessage, error) {
	var raw string
	err := s.db.QueryRowContext(ctx, "SELECT document FROM projects WHERE id = ?", id).Scan(&raw)
	return json.RawMessage(raw), err
}

func (s *Store) SaveProject(ctx context.Context, document json.RawMessage) error {
	var item ProjectTitle
	if err := json.Unmarshal(document, &item); err != nil {
		return err
	}
	if strings.TrimSpace(item.Title) == "" || item.ID == "" {
		return errors.New("схеме нужны идентификатор и название")
	}
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO projects (id, title, document) VALUES (?, ?, ?)
		ON CONFLICT (id) DO UPDATE SET title = excluded.title, document = excluded.document
	`, item.ID, strings.TrimSpace(item.Title), string(document))
	return err
}
