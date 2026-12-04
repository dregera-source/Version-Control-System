// Package store хранит привязки источников кода к проектам.
// В каркасе — только в памяти.
package store

import (
	"context"
	"sort"
	"sync"
	"time"
)

// Binding — привязка источника кода к проекту.
type Binding struct {
	ID        string
	ProjectID string
	Provider  string
	URL       string
	CreatedAt time.Time
}

// Store — хранилище привязок.
type Store interface {
	CreateBinding(ctx context.Context, b Binding) error
	// ListBindings возвращает привязки проекта по времени создания.
	ListBindings(ctx context.Context, projectID string) ([]Binding, error)
}

// Memory — Store в памяти процесса.
type Memory struct {
	mu        sync.RWMutex
	byProject map[string][]Binding
}

var _ Store = (*Memory)(nil)

// NewMemory возвращает пустое хранилище в памяти.
func NewMemory() *Memory {
	return &Memory{byProject: map[string][]Binding{}}
}

func (m *Memory) CreateBinding(_ context.Context, b Binding) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.byProject[b.ProjectID] = append(m.byProject[b.ProjectID], b)
	return nil
}

func (m *Memory) ListBindings(_ context.Context, projectID string) ([]Binding, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := append([]Binding(nil), m.byProject[projectID]...)
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}
