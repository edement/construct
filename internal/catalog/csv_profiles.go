package catalog

import (
	"context"
	"encoding/json"
)

func (s *Store) CSVProfiles(ctx context.Context) ([]json.RawMessage, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT document FROM csv_profiles ORDER BY name")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	profiles := []json.RawMessage{}
	for rows.Next() {
		var raw string
		if err := rows.Scan(&raw); err != nil {
			return nil, err
		}
		profiles = append(profiles, json.RawMessage(raw))
	}
	return profiles, rows.Err()
}

func (s *Store) SaveCSVProfile(ctx context.Context, name string, profile json.RawMessage) error {
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO csv_profiles (name, document) VALUES (?, ?)
		ON CONFLICT (name) DO UPDATE SET document = excluded.document
	`, name, string(profile))
	return err
}
