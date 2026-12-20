// SPDX-License-Identifier: GPL-2.0-only
package storage

import (
	"database/sql"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"

	_ "github.com/ncruces/go-sqlite3/driver"
	_ "github.com/ncruces/go-sqlite3/embed"
)

const LibraryFile = "library.sqlite"

func OpenLibrary(dir string) (*sql.DB, error) {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	path := filepath.Join(dir, LibraryFile)
	file, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	if err := file.Close(); err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite3", path)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	return db, nil
}

func InitLibrary(db *sql.DB) error {
	_, err := db.Exec(`
		CREATE TABLE IF NOT EXISTS library_values (
			name TEXT PRIMARY KEY, payload BLOB NOT NULL
		);
		CREATE TABLE IF NOT EXISTS packages (
			path TEXT PRIMARY KEY, game_key TEXT NOT NULL, payload BLOB NOT NULL
		);
		CREATE INDEX IF NOT EXISTS packages_game_key ON packages(game_key);
		CREATE TABLE IF NOT EXISTS archive_imports (
			path TEXT PRIMARY KEY, checkpoint BLOB NOT NULL
		);
	`)
	return err
}

// ReadLibraryValue imports a legacy JSON document only when its database row is absent.
func ReadLibraryValue(db *sql.DB, dir, name string, value any) error {
	query := `SELECT payload FROM library_values WHERE name = ?`
	var payload []byte
	err := db.QueryRow(query, name).Scan(&payload)
	if errors.Is(err, sql.ErrNoRows) {
		legacy, readErr := Bytes(filepath.Join(dir, name+".json"))
		if readErr != nil && !errors.Is(readErr, os.ErrNotExist) {
			return readErr
		}
		if readErr == nil {
			if err := json.Unmarshal(legacy, value); err != nil {
				return err
			}
		}
		// A concurrent override save takes precedence over legacy input.
		payload, err = json.Marshal(value)
		if err != nil {
			return err
		}
		if _, err := db.Exec(`INSERT OR IGNORE INTO library_values VALUES (?, ?)`, name, payload); err != nil {
			return err
		}
		err = db.QueryRow(query, name).Scan(&payload)
	}
	if err != nil {
		return err
	}
	return json.Unmarshal(payload, value)
}

func WriteLibraryValue(db *sql.DB, name string, value any) error {
	payload, err := json.Marshal(value)
	if err != nil {
		return err
	}
	_, err = db.Exec(`INSERT INTO library_values VALUES (?, ?)
		ON CONFLICT(name) DO UPDATE SET payload = excluded.payload
		WHERE payload != excluded.payload`, name, payload)
	return err
}
