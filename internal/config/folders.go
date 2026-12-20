// SPDX-License-Identifier: GPL-2.0-only
package config

import (
	"path/filepath"
	"slices"
	"strings"
)

var builtInFolders = [...]struct{ name, packageType string }{
	{"Games", "game"}, {"DLC", "dlc"}, {"Updates", "update"},
}

type BuiltInFolder struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Path    string `json:"path"`
	Enabled bool   `json:"enabled"`
}

func (m Mapping) BuiltInFolders() []BuiltInFolder {
	folders := make([]BuiltInFolder, 0, len(builtInFolders))
	for _, folder := range builtInFolders {
		folders = append(folders, BuiltInFolder{
			ID: m.ID + ":" + folder.name, Name: folder.name, Path: filepath.Join(m.Path, folder.name),
			Enabled: !slices.Contains(m.DisabledFolders, folder.name),
		})
	}
	return folders
}

func BuiltInForPath(relative string) (name, packageType string) {
	first, _, nested := strings.Cut(relative, "/")
	if nested {
		for _, folder := range builtInFolders {
			if strings.EqualFold(first, folder.name) {
				return folder.name, folder.packageType
			}
		}
	}
	return "", ""
}

func (m Mapping) AllowsPath(relative string) bool {
	folder, _ := BuiltInForPath(relative)
	return m.Enabled && !slices.Contains(m.DisabledFolders, folder)
}

func (c Config) EnabledScanFolders() map[string]bool {
	folders := map[string]bool{}
	for _, m := range c.EnabledMappings() {
		folders[m.ID] = true
		for _, folder := range m.BuiltInFolders() {
			folders[folder.ID] = folder.Enabled
		}
	}
	return folders
}
