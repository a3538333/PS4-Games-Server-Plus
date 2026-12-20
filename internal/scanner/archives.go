// SPDX-License-Identifier: GPL-2.0-only
package scanner

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"hash/crc32"
	"io"
	"io/fs"
	"maps"
	"math"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"ps4server/internal/config"
	"ps4server/internal/ps4"
	"ps4server/internal/storage"
)

const extractPrefix = ".ps4-extract-"

func isArchive(name string) bool {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".zip", ".rar", ".7z":
		return true
	}
	return false
}

func (e *Engine) importArchives(ctx context.Context, c config.Config, mapping config.Mapping, root string, archives []string) ([]string, error) {
	db, err := storage.OpenLibrary(c.DataDir)
	if err != nil {
		return nil, err
	}
	defer db.Close()

	firstVolumes := make(map[string]bool)
	for _, source := range archives {
		if group, first := numberedRARGroup(source); first {
			firstVolumes[group] = true
		}
	}
	waitingGroups := make(map[string]bool)
	var paths []string
	for _, source := range archives {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		relative, _ := filepath.Rel(root, source)
		relative = filepath.ToSlash(relative)
		if group, first := numberedRARGroup(source); group != "" && !first {
			if firstVolumes[group] || waitingGroups[group] {
				e.packageScanned(mapping, relative)
			} else {
				reason := "waiting for the first RAR volume"
				e.packageFailed(mapping, relative, source, reason)
				e.issue(fmt.Sprintf("Archive %s: %s", relative, reason))
				waitingGroups[group] = true
			}
			continue
		}
		e.mu.Lock()
		e.job.Phase, e.job.Current = "extracting", relative
		e.mu.Unlock()
		e.Log("Importing archive: " + relative)
		extracted, err := importArchive(ctx, db, source)
		paths = append(paths, extracted...)
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if err != nil {
			e.packageFailed(mapping, relative, source, err.Error())
			e.issue(fmt.Sprintf("Archive %s: %v", relative, err))
			continue
		}
		e.packageScanned(mapping, relative)
		e.Log("Imported files and removed archive: " + relative)
	}
	return paths, nil
}

type archiveStamp struct {
	Size     int64
	Modified int64
	Change   string
}

func stampArchive(info fs.FileInfo) archiveStamp {
	return archiveStamp{info.Size(), info.ModTime().UnixNano(), storage.ChangeStamp(info)}
}

type archiveCheckpoint struct {
	Source  archiveStamp
	Volumes map[string]archiveStamp
	Stage   string
	Ready   bool
	Files   map[string]archiveStamp
}

func saveArchiveCheckpoint(db *sql.DB, source string, checkpoint archiveCheckpoint) error {
	data, err := json.Marshal(checkpoint)
	if err != nil {
		return err
	}
	_, err = db.Exec(`INSERT OR REPLACE INTO archive_imports VALUES (?, ?)`, source, data)
	return err
}

func importArchive(ctx context.Context, db *sql.DB, source string) ([]string, error) {
	info, err := os.Lstat(source)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, errors.New("archive is not a regular file")
	}
	fingerprint := stampArchive(info)
	var volumes map[string]archiveStamp
	if strings.EqualFold(filepath.Ext(source), ".rar") {
		volumes, err = rarSiblings(source)
		if err != nil {
			return nil, err
		}
	}
	dest := source + ".pkgs"
	dir := filepath.Dir(source)
	var data []byte
	var checkpoint archiveCheckpoint
	var stage string
	err = db.QueryRow(`SELECT checkpoint FROM archive_imports WHERE path = ?`, source).Scan(&data)
	if err == nil {
		if err := json.Unmarshal(data, &checkpoint); err != nil {
			return nil, err
		}
		if !strings.HasPrefix(checkpoint.Stage, extractPrefix) || filepath.Base(checkpoint.Stage) != checkpoint.Stage {
			return nil, errors.New("invalid archive checkpoint")
		}
		previousStage := filepath.Join(dir, checkpoint.Stage)
		if checkpoint.Source == fingerprint && maps.Equal(checkpoint.Volumes, volumes) {
			if checkpoint.Ready {
				return finishArchive(ctx, db, source, info, dest, checkpoint, volumes)
			}
			switch output, err := os.Lstat(previousStage); {
			case err == nil && output.IsDir():
				stage = previousStage
			case err == nil:
				return nil, errors.New("extraction staging path is not a directory")
			case !errors.Is(err, os.ErrNotExist):
				return nil, err
			}
		} else if checkpoint.Ready && checkpoint.Source == fingerprint && len(volumes) < len(checkpoint.Volumes) &&
			volumeSubset(volumes, checkpoint.Volumes) {
			// Cleanup removes the first volume last. A published extraction
			// can resume deleting the remaining, unchanged volumes.
			if _, err := os.Lstat(previousStage); errors.Is(err, os.ErrNotExist) {
				return finishArchive(ctx, db, source, info, dest, checkpoint, volumes)
			}
			return nil, errors.New("RAR volume set changed before publication")
		} else if err := os.RemoveAll(previousStage); err != nil {
			return nil, err
		}
	} else if !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	if _, err := os.Lstat(dest); err == nil {
		return nil, fmt.Errorf("output directory already exists: %s", dest)
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	if stage == "" {
		stage, err = os.MkdirTemp(dir, extractPrefix)
		if err != nil {
			return nil, err
		}
		checkpoint = archiveCheckpoint{Source: fingerprint, Volumes: volumes, Stage: filepath.Base(stage), Files: map[string]archiveStamp{}}
		if err := saveArchiveCheckpoint(db, source, checkpoint); err != nil {
			os.Remove(stage)
			return nil, err
		}
	}
	defer func() {
		if len(checkpoint.Files) == 0 {
			os.RemoveAll(stage)
		}
	}()
	if checkpoint.Files == nil {
		checkpoint.Files = map[string]archiveStamp{}
	}
	err = extractArchive(ctx, source, info, volumes, stage, checkpoint.Files, func() error {
		return saveArchiveCheckpoint(db, source, checkpoint)
	})
	if err != nil {
		return nil, err
	}
	checkpoint.Ready = true
	if err := saveArchiveCheckpoint(db, source, checkpoint); err != nil {
		return nil, err
	}
	return finishArchive(ctx, db, source, info, dest, checkpoint, volumes)
}

func volumeSubset(current, original map[string]archiveStamp) bool {
	for name, info := range current {
		if expected, ok := original[name]; !ok || expected != info {
			return false
		}
	}
	return true
}

func finishArchive(ctx context.Context, db *sql.DB, source string, original fs.FileInfo, dest string, checkpoint archiveCheckpoint, volumes map[string]archiveStamp) ([]string, error) {
	if err := unchangedArchive(source, original); err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if volumes != nil {
		actual, err := rarSiblings(source)
		if err != nil {
			return nil, err
		}
		if !maps.Equal(volumes, actual) {
			return nil, errors.New("RAR volume set changed during extraction")
		}
	}
	stage := filepath.Join(filepath.Dir(source), checkpoint.Stage)
	target := dest
	if _, err := os.Lstat(stage); err == nil {
		target = stage
		if _, err := os.Lstat(dest); err == nil {
			return nil, fmt.Errorf("output directory already exists: %s", dest)
		} else if !errors.Is(err, os.ErrNotExist) {
			return nil, err
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	// On restart the checkpoint can point to the staged directory or the final
	// directory if publication completed but removing the source did not.
	if err := checkExtractedFiles(target, checkpoint.Files); err != nil {
		return nil, err
	}
	if target == stage {
		if err := os.Rename(stage, dest); err != nil {
			return nil, err
		}
	}
	paths := make([]string, 0, len(checkpoint.Files))
	for name := range checkpoint.Files {
		if strings.EqualFold(filepath.Ext(name), ".pkg") {
			paths = append(paths, filepath.Join(dest, name))
		}
	}
	if err := ctx.Err(); err != nil {
		return paths, err
	}
	if err := unchangedArchive(source, original); err != nil {
		return paths, err
	}
	for _, name := range slices.Sorted(maps.Keys(volumes)) {
		volume := filepath.Join(filepath.Dir(source), name)
		info, err := os.Lstat(volume)
		if err != nil {
			return paths, err
		}
		if !info.Mode().IsRegular() || stampArchive(info) != volumes[name] {
			return paths, fmt.Errorf("RAR volume changed: %s", name)
		}
		if err := os.Remove(volume); err != nil {
			return paths, fmt.Errorf("files saved but RAR volume could not be removed: %w", err)
		}
	}
	if err := os.Remove(source); err != nil {
		return paths, fmt.Errorf("packages saved but source archive could not be removed: %w", err)
	}
	_, err := db.Exec(`DELETE FROM archive_imports WHERE path = ?`, source)
	return paths, err
}

func unchangedArchive(source string, original fs.FileInfo) error {
	current, err := os.Lstat(source)
	if err != nil {
		return err
	}
	if !current.Mode().IsRegular() || !os.SameFile(current, original) || stampArchive(current) != stampArchive(original) {
		return errors.New("archive changed during extraction")
	}
	return nil
}

func checkExtractedFiles(dir string, files map[string]archiveStamp) error {
	info, err := os.Lstat(dir)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return errors.New("extraction output is not a directory")
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	if len(entries) != len(files) {
		return errors.New("extraction output was changed")
	}
	for _, entry := range entries {
		expected, exists := files[entry.Name()]
		actual, err := entry.Info()
		if err != nil {
			return err
		}
		if !exists || !actual.Mode().IsRegular() || stampArchive(actual) != expected {
			return fmt.Errorf("extraction output was changed: %s", entry.Name())
		}
	}
	return nil
}

type archiveInput struct {
	ctx context.Context
	io.Reader
}

func (r archiveInput) Read(p []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.Reader.Read(p)
}

func extractArchive(ctx context.Context, source string, original fs.FileInfo, volumes map[string]archiveStamp, stage string, files map[string]archiveStamp, saveProgress func() error) error {
	executable, cleanup, err := openSevenZip()
	if err != nil {
		return err
	}
	defer cleanup()
	if numberedRAR.MatchString(filepath.Base(source)) && len(volumes) == 0 {
		return errors.New("waiting for the remaining RAR volumes")
	}
	input, cleanupVolumes, err := prepareRARSource(source, volumes)
	if err != nil {
		return err
	}
	defer cleanupVolumes()
	total := original.Size()
	for _, volume := range volumes {
		total += volume.Size
	}
	members, err := listSevenZip(ctx, executable, input, 1+len(volumes), total)
	if err != nil {
		return err
	}
	if len(members) == 0 {
		return errors.New("archive contains no PKG or supported cheat files (JSON, SHN, MC4)")
	}
	seen := make(map[string]bool, len(members))
	for _, member := range members {
		if err := ctx.Err(); err != nil {
			return err
		}
		base := path.Base(strings.ReplaceAll(member.name, "\\", "/"))
		if !filepath.IsLocal(base) || strings.ContainsAny(base, `<>:"/\|?*`) || member.size >= math.MaxInt64 {
			return fmt.Errorf("invalid archive entry: %q", member.name)
		}
		folded := strings.ToLower(base)
		if seen[folded] {
			return fmt.Errorf("duplicate archive entry filename: %q", base)
		}
		seen[folded] = true
		output := filepath.Join(stage, base)
		if previous, err := os.Lstat(output); err == nil {
			if !previous.Mode().IsRegular() {
				return fmt.Errorf("staged package is not a regular file: %q", base)
			}
			if expected, done := files[base]; done && stampArchive(previous) == expected {
				continue
			}
			// An interruption can leave a partially written member in staging.
			if err := os.Remove(output); err != nil {
				return err
			}
		} else if !errors.Is(err, os.ErrNotExist) {
			return err
		}
		delete(files, base)
		reader, err := startSevenZip(ctx, executable, "x", "-so", "-spd", "-bd", "-bso0", "-bse2", "-bsp0", "-mmt1", "-sccUTF-8", "--", input, member.name)
		if err != nil {
			return err
		}
		stamp, err := writeExtractedFile(ctx, output, reader, int64(member.size), member.crc)
		reader.Close()
		if err != nil {
			return fmt.Errorf("%s (7-Zip method %s): %w", base, member.method, err)
		}
		files[base] = stamp
		if err := saveProgress(); err != nil {
			delete(files, base)
			return err
		}
	}
	return nil
}

func keepArchiveFile(name string) bool {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".pkg", ".json", ".shn", ".mc4":
		return true
	}
	return false
}

func writeExtractedFile(ctx context.Context, path string, input io.Reader, size int64, checksum uint32) (archiveStamp, error) {
	output, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return archiveStamp{}, err
	}
	saved := false
	defer func() {
		output.Close()
		if !saved {
			os.Remove(path)
		}
	}()
	hash := crc32.NewIEEE()
	n, err := io.Copy(io.MultiWriter(output, hash), io.LimitReader(archiveInput{ctx, input}, size+1))
	if err != nil {
		return archiveStamp{}, err
	}
	if n != size || checksum != 0 && hash.Sum32() != checksum {
		return archiveStamp{}, errors.New("file size or checksum mismatch")
	}
	if err := output.Sync(); err != nil {
		return archiveStamp{}, err
	}
	if err := output.Close(); err != nil {
		return archiveStamp{}, err
	}
	if strings.EqualFold(filepath.Ext(path), ".pkg") {
		if _, err := ps4.Inspect(path); err != nil {
			return archiveStamp{}, fmt.Errorf("unreadable PS4 package: %w", err)
		}
	}
	info, err := os.Stat(path)
	if err != nil {
		return archiveStamp{}, err
	}
	saved = true
	return stampArchive(info), nil
}
