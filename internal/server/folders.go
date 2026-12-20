// SPDX-License-Identifier: GPL-2.0-only
package server

import (
	"net/http"
	"ps4server/internal/accounts"
	"ps4server/internal/config"
	"slices"
	"strings"
)

type folderView struct {
	config.Mapping
	BuiltIns []config.BuiltInFolder `json:"builtins"`
}

func folderViews(mappings []config.Mapping) []folderView {
	views := make([]folderView, 0, len(mappings))
	for _, mapping := range mappings {
		views = append(views, folderView{Mapping: mapping, BuiltIns: mapping.BuiltInFolders()})
	}
	return views
}

func (a *App) folders(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodPost && r.Method != http.MethodPatch && r.Method != http.MethodDelete {
		fail(w, 405, "unsupported folder operation")
		return
	}
	var input struct {
		ID          string   `json:"id"`
		IDs         []string `json:"ids"`
		Name        *string  `json:"name"`
		Path        *string  `json:"path"`
		Enabled     *bool    `json:"enabled"`
		AutoExtract *bool    `json:"auto_extract"`
	}
	if r.Method != http.MethodGet && !decode(w, r, &input) {
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if !a.adminLocked(r) {
		fail(w, 403, "administrator access required")
		return
	}
	c := a.cfg
	if r.Method == http.MethodGet {
		jsonOut(w, 200, folderViews(c.Mappings))
		return
	}
	c.Mappings = append([]config.Mapping{}, c.Mappings...)
	if r.Method == http.MethodDelete {
		if len(input.IDs) == 0 {
			fail(w, 400, "select at least one folder")
			return
		}
		remove := make(map[string]bool, len(input.IDs))
		for _, id := range input.IDs {
			if strings.Contains(id, ":") {
				fail(w, 400, "built-in folders cannot be removed")
				return
			}
			remove[id] = true
		}
		remaining := c.Mappings[:0]
		for _, m := range c.Mappings {
			if !remove[m.ID] {
				remaining = append(remaining, m)
			}
		}
		c.Mappings = remaining
	} else if root, _, builtIn := strings.Cut(input.ID, ":"); r.Method == http.MethodPatch && builtIn {
		if input.Enabled == nil || input.Name != nil || input.Path != nil || input.AutoExtract != nil {
			fail(w, 400, "built-in folders can only be enabled or disabled")
			return
		}
		found := false
		for i := range c.Mappings {
			mapping := &c.Mappings[i]
			if mapping.ID != root {
				continue
			}
			for _, folder := range mapping.BuiltInFolders() {
				if folder.ID != input.ID {
					continue
				}
				mapping.DisabledFolders = slices.DeleteFunc(slices.Clone(mapping.DisabledFolders), func(name string) bool { return name == folder.Name })
				if !*input.Enabled {
					mapping.DisabledFolders = append(mapping.DisabledFolders, folder.Name)
				}
				found = true
				break
			}
			break
		}
		if !found {
			fail(w, 404, "folder no longer exists")
			return
		}
	} else {
		var current *config.Mapping
		if r.Method == http.MethodPost {
			c.Mappings = append(c.Mappings, config.Mapping{ID: "folder-" + config.Token()[:12], Enabled: true})
			current = &c.Mappings[len(c.Mappings)-1]
		} else {
			for i := range c.Mappings {
				if c.Mappings[i].ID == input.ID {
					current = &c.Mappings[i]
					break
				}
			}
		}
		if current == nil {
			fail(w, 404, "folder no longer exists")
			return
		}
		old := *current
		if input.Name != nil {
			current.Name = strings.TrimSpace(*input.Name)
		}
		if input.Path != nil {
			current.Path = strings.TrimSpace(*input.Path)
		}
		if input.Enabled != nil {
			current.Enabled = *input.Enabled
		}
		if input.AutoExtract != nil {
			current.AutoExtract = *input.AutoExtract
		}
		if current.Enabled && (!old.Enabled || current.Path != old.Path) {
			if err := CheckPath(current.Path); err != nil {
				fail(w, 400, "select a readable package folder")
				return
			}
		}
	}
	if !a.saveFolderSettingsLocked(w, c) {
		return
	}
	a.folderRevision++
	jsonOut(w, 200, folderViews(c.Mappings))
}

func (a *App) scanSchedule(w http.ResponseWriter, r *http.Request) {
	var scan config.Scan
	if !decode(w, r, &scan) {
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if !a.adminLocked(r) {
		fail(w, 403, "administrator access required")
		return
	}
	c := a.cfg
	c.Scan = scan
	if a.saveFolderSettingsLocked(w, c) {
		jsonOut(w, 200, scan)
	}
}

func (a *App) adminLocked(r *http.Request) bool {
	s, ok := a.authLocked(r)
	return ok && !s.Setup && s.User.Role == accounts.Admin
}

func (a *App) saveFolderSettingsLocked(w http.ResponseWriter, c config.Config) bool {
	if err := c.Validate(); err != nil {
		fail(w, 400, err.Error())
		return false
	}
	if err := config.Save(a.path, c); err != nil {
		fail(w, 500, "could not persist settings")
		return false
	}
	a.cfg = c
	return true
}
