// SPDX-License-Identifier: GPL-2.0-only
package scanner

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
)

var (
	numberedRAR = regexp.MustCompile(`(?i)^(.*\.part)([0-9]+)((?:of[0-9]+)?\.rar)$`)
	oldRARPart  = regexp.MustCompile(`(?i)^\.[r-z][0-9]{2}$`)
)

func numberedRARGroup(source string) (string, bool) {
	match := numberedRAR.FindStringSubmatch(filepath.Base(source))
	if match == nil {
		return "", false
	}
	return filepath.Join(filepath.Dir(source), strings.ToLower(match[1]+match[3])), strings.TrimLeft(match[2], "0") == "1"
}

// Let 7-Zip find volumes on case-sensitive filesystems without renaming
// or copying the originals. Windows normally resolves names case-insensitively.
func prepareRARSource(source string, volumes map[string]archiveStamp) (string, func(), error) {
	if len(volumes) == 0 || runtime.GOOS == "windows" {
		return source, func() {}, nil
	}
	dir, err := os.MkdirTemp("", "ps4-rar-volumes-")
	if err != nil {
		return "", nil, err
	}
	cleanup := func() { os.RemoveAll(dir) }
	link := func(original string) (string, error) {
		name := filepath.Join(dir, strings.ToLower(filepath.Base(original)))
		return name, os.Symlink(original, name)
	}
	first, err := link(source)
	if err != nil {
		cleanup()
		return "", nil, err
	}
	for name := range volumes {
		if _, err := link(filepath.Join(filepath.Dir(source), name)); err != nil {
			cleanup()
			return "", nil, err
		}
	}
	return first, cleanup, nil
}

// rarSiblings limits volume discovery to the same directory and a matching RAR name.
func rarSiblings(source string) (map[string]archiveStamp, error) {
	dir, first := filepath.Dir(source), filepath.Base(source)
	numbered := numberedRAR.FindStringSubmatch(first)
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	parts := make(map[string]archiveStamp)
	names := make(map[string]bool)
	for _, entry := range entries {
		name := entry.Name()
		if name == first {
			continue
		}
		if numbered != nil {
			match := numberedRAR.FindStringSubmatch(name)
			if match == nil || !strings.EqualFold(match[1], numbered[1]) || !strings.EqualFold(match[3], numbered[3]) {
				continue
			}
		} else {
			ext := filepath.Ext(name)
			if !oldRARPart.MatchString(ext) || !strings.EqualFold(strings.TrimSuffix(name, ext), strings.TrimSuffix(first, filepath.Ext(first))) {
				continue
			}
		}
		folded := strings.ToLower(name)
		if names[folded] || strings.EqualFold(name, first) {
			return nil, fmt.Errorf("ambiguous RAR volume name: %s", name)
		}
		names[folded] = true
		info, err := entry.Info()
		if err != nil {
			return nil, err
		}
		if !info.Mode().IsRegular() {
			return nil, fmt.Errorf("RAR volume is not a regular file: %s", name)
		}
		parts[name] = stampArchive(info)
	}
	return parts, nil
}
