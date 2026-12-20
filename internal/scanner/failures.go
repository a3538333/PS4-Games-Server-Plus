// SPDX-License-Identifier: GPL-2.0-only
package scanner

import (
	"errors"
	"os"
	"path/filepath"
	"ps4server/internal/config"
	"ps4server/internal/storage"
	"sort"
	"time"
)

type PackageFailure struct {
	Path     string    `json:"path"`
	Reason   string    `json:"reason"`
	Attempts int       `json:"attempts"`
	Last     time.Time `json:"last"`
}

const failuresFile = "scan-failures.json"

func loadFailures(dir string) (map[string]PackageFailure, error) {
	failures := map[string]PackageFailure{}
	if err := storage.Read(filepath.Join(dir, failuresFile), &failures); err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	if failures == nil {
		failures = map[string]PackageFailure{}
	}
	return failures, nil
}

func failureKey(m config.Mapping, relative string) string {
	return preferenceKey(Cached{Mapping: m.ID, Root: m.Path, Relative: relative})
}

func (e *Engine) packageFailed(m config.Mapping, relative, path, reason string) {
	e.failureMu.Lock()
	defer e.failureMu.Unlock()
	key := failureKey(m, relative)
	failure := e.failures[key]
	failure.Path, failure.Reason, failure.Last = path, reason, time.Now()
	failure.Attempts++
	e.failures[key] = failure
	e.failuresDirty = true
}

func (e *Engine) packageScanned(m config.Mapping, relative string) {
	e.failureMu.Lock()
	defer e.failureMu.Unlock()
	key := failureKey(m, relative)
	if _, exists := e.failures[key]; exists {
		delete(e.failures, key)
		e.failuresDirty = true
	}
}

func (e *Engine) Failures() []PackageFailure {
	e.failureMu.Lock()
	defer e.failureMu.Unlock()
	list := make([]PackageFailure, 0, len(e.failures))
	for _, failure := range e.failures {
		list = append(list, failure)
	}
	sort.Slice(list, func(i, j int) bool { return list[i].Last.After(list[j].Last) })
	return list
}

func (e *Engine) saveFailures(dir string) error {
	e.failureMu.Lock()
	defer e.failureMu.Unlock()
	if !e.failuresDirty {
		return nil
	}
	if err := storage.JSON(filepath.Join(dir, failuresFile), e.failures); err != nil {
		return err
	}
	e.failuresDirty = false
	return nil
}
