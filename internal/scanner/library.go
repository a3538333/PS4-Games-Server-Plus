// SPDX-License-Identifier: GPL-2.0-only
package scanner

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"ps4server/internal/config"
	"ps4server/internal/ps4"
	"ps4server/internal/storage"
)

var contentTitle = regexp.MustCompile(`-([A-Z]{4}[0-9]{5})(?:_|-|$)`)

func packagePath(v Cached) string {
	return "/pkg/" + v.Mapping + "/" + v.Relative
}

func gameKey(v Cached) string {
	if title := strings.ToUpper(strings.TrimSpace(v.Package.TitleID)); title != "" {
		return "title:" + title
	}
	if content := strings.ToUpper(v.Package.ContentID); content != "" {
		if match := contentTitle.FindStringSubmatch(content); match != nil {
			return "title:" + match[1]
		}
		return "content:" + content
	}
	return "package:" + packagePath(v)
}

func loadPackages(dir string) ([]Cached, error) {
	db, err := storage.OpenLibrary(dir)
	if err != nil {
		return nil, err
	}
	defer db.Close()
	if err := storage.InitLibrary(db); err != nil {
		return nil, err
	}
	var initialized bool
	if err := db.QueryRow(`SELECT EXISTS(SELECT 1 FROM library_values WHERE name = 'package-schema')`).Scan(&initialized); err != nil {
		return nil, err
	}
	if !initialized {
		s := State{Version: 1}
		if err := storage.Read(filepath.Join(dir, "scan-cache.json"), &s); err != nil && !errors.Is(err, os.ErrNotExist) {
			return nil, err
		}
		if s.Version != 1 {
			return nil, errors.New("unsupported scan cache version")
		}
		return s.Entries, replacePackages(db, s.Entries)
	}
	return queryPackages(db, `SELECT payload FROM packages ORDER BY path`)
}

func savePackages(dir string, entries []Cached) error {
	db, err := storage.OpenLibrary(dir)
	if err != nil {
		return err
	}
	defer db.Close()
	return replacePackages(db, entries)
}

func replacePackages(db *sql.DB, entries []Cached) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`DELETE FROM packages`); err != nil {
		return err
	}
	stmt, err := tx.Prepare(`INSERT INTO packages(path, game_key, payload) VALUES (?, ?, ?)`)
	if err != nil {
		return err
	}
	defer stmt.Close()
	for _, entry := range entries {
		payload, err := json.Marshal(entry)
		if err != nil {
			return err
		}
		if _, err := stmt.Exec(packagePath(entry), gameKey(entry), payload); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(`INSERT OR IGNORE INTO library_values VALUES ('package-schema', '1')`); err != nil {
		return err
	}
	return tx.Commit()
}

func queryPackages(db *sql.DB, query string, args ...any) ([]Cached, error) {
	rows, err := db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var entries []Cached
	for rows.Next() {
		var payload []byte
		var entry Cached
		if err := rows.Scan(&payload); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(payload, &entry); err != nil {
			return nil, err
		}
		entries = append(entries, entry)
	}
	return entries, rows.Err()
}

type PackageDetails struct {
	URL     string            `json:"package_url"`
	Package Record            `json:"package"`
	Related map[string]Record `json:"related"`
}

// Details resolves the stored family while applying the same publication rules as the feed.
func (e *Engine) Details(c config.Config, escapedPath string, technical bool) (PackageDetails, ps4.Package, error) {
	var details PackageDetails
	var metadata ps4.Package
	path, err := url.PathUnescape(escapedPath)
	if err != nil || !strings.HasPrefix(path, "/pkg/") {
		return details, metadata, ErrPackageNotFound
	}
	e.catalogMu.Lock()
	defer e.catalogMu.Unlock()
	db, err := storage.OpenLibrary(c.DataDir)
	if err != nil {
		return details, metadata, err
	}
	defer db.Close()
	const selected = `SELECT payload FROM packages WHERE path = ?`
	query := selected
	if !technical {
		query = `SELECT payload FROM packages WHERE game_key = (SELECT game_key FROM packages WHERE path = ?)`
	}
	entries, err := queryPackages(db, query, path)
	if err != nil {
		return details, metadata, err
	}
	catalogs := e.catalogsLocked(c)
	details.Related = make(map[string]Record, len(entries))
	for _, entry := range entries {
		address := PackageURL(c, entry)
		record, published := catalogs[entry.Category].Data[address]
		if !published {
			continue
		}
		if packagePath(entry) == path {
			details.URL, details.Package, metadata = address, record, entry.Package
		}
		if !technical {
			details.Related[address] = record
		}
	}
	if details.URL == "" {
		return details, metadata, ErrPackageNotFound
	}
	return details, metadata, nil
}
