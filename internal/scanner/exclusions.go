// SPDX-License-Identifier: GPL-2.0-only
package scanner

import (
	"encoding/json"
	"errors"
	"path/filepath"
	"ps4server/internal/config"
	"ps4server/internal/storage"
)

var ErrPackageNotFound = errors.New("package is no longer in the library")

func preferenceKey(v Cached) string {
	b, _ := json.Marshal([]string{v.Mapping, v.Root, v.Relative})
	return string(b)
}

func applyExclusions(c config.Config, cats map[string]Catalog, entries []Cached, exclusions map[string]bool) {
	for _, v := range entries {
		cat := cats[v.Category]
		url := PackageURL(c, v)
		record := cat.Data[url]
		record.Excluded = exclusions[preferenceKey(v)]
		cat.Data[url] = record
	}
}

// SetExcluded marks packages for client-side hiding while retaining their web entries.
func (e *Engine) SetExcluded(c config.Config, packageURL string, excluded bool) error {
	e.catalogMu.Lock()
	defer e.catalogMu.Unlock()
	entries := e.PublishedPackages(c)
	var selected *Cached
	for i := range entries {
		v := &entries[i]
		if PackageURL(c, *v) != packageURL {
			continue
		}
		for _, m := range c.Mappings {
			if m.Enabled && m.ID == v.Mapping && m.Path == v.Root {
				selected = v
				break
			}
		}
	}
	if selected == nil {
		return ErrPackageNotFound
	}
	cats := e.catalogsLocked(c)
	// Copy the affected catalog: existing HTTP requests may still encode the
	// previous immutable view while the preference is saved.
	updated := make(map[string]Catalog, len(cats))
	for category, cat := range cats {
		updated[category] = cat
	}
	cat := Catalog{Data: make(map[string]Record, len(cats[selected.Category].Data))}
	for url, record := range cats[selected.Category].Data {
		cat.Data[url] = record
	}
	record := cat.Data[packageURL]
	record.Excluded = excluded
	cat.Data[packageURL] = record
	updated[selected.Category] = cat
	next := make(map[string]bool, len(e.exclusions)+1)
	for k, v := range e.exclusions {
		next[k] = v
	}
	if excluded {
		next[preferenceKey(*selected)] = true
	} else {
		delete(next, preferenceKey(*selected))
	}
	if err := storage.JSON(filepath.Join(c.DataDir, "exclusions.json"), next); err != nil {
		return err
	}
	e.exclusions = next
	e.mu.Lock()
	e.revision++
	e.catalogRevision = e.revision
	e.published = updated
	e.mu.Unlock()
	return nil
}
