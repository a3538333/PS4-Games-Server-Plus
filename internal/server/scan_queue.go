// SPDX-License-Identifier: GPL-2.0-only
package server

import (
	"context"
	"errors"
	"fmt"
	"ps4server/internal/config"
	"sync"
)

type folderScan struct {
	ID      string `json:"id"`
	Source  string `json:"source"`
	Phase   string `json:"phase"`
	Visited int    `json:"visited"`
	Total   int    `json:"total"`
	Issues  int    `json:"issues"`
	force   bool
}

type scanQueue struct {
	mu      sync.Mutex
	jobs    map[string]folderScan
	pending []string
	active  string
	running bool
	cancel  context.CancelFunc
}

func scanLabel(c config.Config, id string) string {
	for _, m := range c.Mappings {
		name := m.Name
		if name == "" {
			name = m.Path
		}
		if m.ID == id {
			return name
		}
		for _, folder := range m.BuiltInFolders() {
			if folder.ID == id {
				return name + " / " + folder.Name
			}
		}
	}
	return id
}

func (a *App) enqueueScans(c config.Config, ids []string, source string, force bool) error {
	if ids == nil {
		for _, m := range c.Mappings {
			if m.Enabled {
				ids = append(ids, m.ID)
			}
		}
	}
	if len(ids) == 0 {
		return errors.New("select at least one enabled folder")
	}
	enabled := c.EnabledScanFolders()
	for _, id := range ids {
		if !enabled[id] {
			return errors.New("selected folder is disabled or missing")
		}
	}
	q := &a.scanQueue
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.jobs == nil {
		q.jobs = map[string]folderScan{}
	}
	for _, id := range ids {
		if job := q.jobs[id]; job.Phase == "queued" || id == q.active {
			continue
		}
		q.jobs[id] = folderScan{ID: id, Phase: "queued", Source: source, force: force}
		q.pending = append(q.pending, id)
	}
	if !q.running {
		q.running = true
		go a.runScanQueue()
	}
	return nil
}

func (a *App) runScanQueue() {
	q := &a.scanQueue
	for {
		q.mu.Lock()
		if len(q.pending) == 0 || a.ctx.Err() != nil {
			q.running = false
			q.mu.Unlock()
			return
		}
		id := q.pending[0]
		q.pending = q.pending[1:]
		job := q.jobs[id]
		job.Phase = "discovering"
		q.jobs[id] = job
		ctx, cancel := context.WithCancel(a.ctx)
		q.active, q.cancel = id, cancel
		q.mu.Unlock()

		c, engine := a.Config(), a.Engine()
		label := scanLabel(c, id)
		if !c.EnabledScanFolders()[id] {
			engine.Log(fmt.Sprintf("[%s] Scan skipped for %s: folder is disabled or missing", job.Source, label))
			job.Phase = "cancelled"
		} else {
			engine.Log(fmt.Sprintf("[%s] Scanning %s", job.Source, label))
			err := engine.RunMappings(ctx, c, job.force, []string{id})
			status := engine.Status()
			job.Visited, job.Total = status.Visited, status.Total
			job.Issues = len(status.Errors)
			job.Phase = status.Phase
			if err != nil && ctx.Err() == nil {
				job.Phase = "failed"
				engine.Log(fmt.Sprintf("[%s] Scan failed for %s: %v", job.Source, label, err))
			} else {
				engine.Log(fmt.Sprintf("[%s] %s: %s (%d/%d packages, %d issues)", job.Source, label, job.Phase, job.Visited, job.Total, len(status.Errors)))
			}
		}
		cancel()
		q.mu.Lock()
		q.jobs[id] = job
		q.active, q.cancel = "", nil
		q.mu.Unlock()
	}
}

func (a *App) scanJobs() map[string]folderScan {
	engine := a.Engine()
	q := &a.scanQueue
	q.mu.Lock()
	defer q.mu.Unlock()
	jobs := make(map[string]folderScan, len(q.jobs))
	for id, job := range q.jobs {
		jobs[id] = job
	}
	if q.active != "" {
		if status := engine.Status(); status.Running {
			job := jobs[q.active]
			job.Phase, job.Visited, job.Total = status.Phase, status.Visited, status.Total
			jobs[q.active] = job
		}
	}
	return jobs
}

func (a *App) cancelScans() {
	q := &a.scanQueue
	q.mu.Lock()
	defer q.mu.Unlock()
	for _, id := range q.pending {
		job := q.jobs[id]
		job.Phase = "cancelled"
		q.jobs[id] = job
	}
	q.pending = nil
	if q.cancel != nil {
		q.cancel()
	}
}

func (a *App) scansPending() bool {
	q := &a.scanQueue
	q.mu.Lock()
	defer q.mu.Unlock()
	return q.running
}
