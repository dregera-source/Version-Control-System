// Package api — публичный интерфейс модуля registry для других модулей.
//
// Другие модули импортируют из registry только этот пакет (ADR-001, п. 4);
// это проверяет tools/archlint.
package api

import (
	"context"
	"errors"
	"time"
)

// ErrProjectNotFound — проекта с таким идентификатором нет.
var ErrProjectNotFound = errors.New("registry: project not found")

// Project — проект в организации.
type Project struct {
	ID        string
	Org       string
	Slug      string
	Name      string
	CreatedAt time.Time
	UpdatedAt time.Time
}

// Projects даёт другим модулям доступ к проектам только на чтение.
type Projects interface {
	// GetProject возвращает проект или ErrProjectNotFound.
	GetProject(ctx context.Context, id string) (Project, error)
}
