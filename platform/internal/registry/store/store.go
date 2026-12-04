// Package store хранит данные модуля registry.
//
// В каркасе есть только реализация в памяти; реализация на PostgreSQL
// (схема registry, internal/registry/migrations) появится в срезе 1 этапа 1.
package store

import (
	"context"
	"errors"
	"sort"
	"sync"

	"platform.example/platform/internal/registry/api"
)

var (
	// ErrNotFound — записи нет.
	ErrNotFound = errors.New("store: not found")
	// ErrSlugTaken — в организации уже есть проект с таким slug.
	ErrSlugTaken = errors.New("store: slug taken")
)

// Store — хранилище проектов.
type Store interface {
	CreateProject(ctx context.Context, p api.Project) error
	GetProject(ctx context.Context, id string) (api.Project, error)
	// ListProjects возвращает до limit проектов организации с ID больше after,
	// упорядоченных по ID (то есть по времени создания).
	ListProjects(ctx context.Context, org, after string, limit int) ([]api.Project, error)
}

// Memory — Store в памяти процесса. Безопасен для параллельного использования.
type Memory struct {
	mu    sync.RWMutex
	byID  map[string]api.Project
	slugs map[[2]string]string // {org, slug} → id
}

var _ Store = (*Memory)(nil)

// NewMemory возвращает пустое хранилище в памяти.
func NewMemory() *Memory {
	return &Memory{byID: map[string]api.Project{}, slugs: map[[2]string]string{}}
}

func (m *Memory) CreateProject(_ context.Context, p api.Project) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	key := [2]string{p.Org, p.Slug}
	if _, ok := m.slugs[key]; ok {
		return ErrSlugTaken
	}
	m.byID[p.ID] = p
	m.slugs[key] = p.ID
	return nil
}

func (m *Memory) GetProject(_ context.Context, id string) (api.Project, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	p, ok := m.byID[id]
	if !ok {
		return api.Project{}, ErrNotFound
	}
	return p, nil
}

func (m *Memory) ListProjects(_ context.Context, org, after string, limit int) ([]api.Project, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	var out []api.Project
	for _, p := range m.byID {
		if p.Org == org && p.ID > after {
			out = append(out, p)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	if len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}
