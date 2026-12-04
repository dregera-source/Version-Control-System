package registry

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"regexp"
	"time"
	"unicode/utf8"

	"platform.example/platform/internal/core/ids"
	"platform.example/platform/internal/registry/api"
	"platform.example/platform/internal/registry/store"
)

// idPrefix — префикс идентификаторов проектов.
const idPrefix = "prj"

var slugRe = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$`)

// errSlugTaken — проект с таким slug в организации уже есть.
var errSlugTaken = errors.New("slug taken")

// errBadCursor — курсор пагинации не распознан.
var errBadCursor = errors.New("bad cursor")

// fieldError — недопустимое значение поля.
type fieldError struct{ field, message string }

// validationError — одно или несколько недопустимых полей.
type validationError struct{ fields []fieldError }

func (e *validationError) Error() string { return fmt.Sprintf("validation failed: %v", e.fields) }

// Service — логика модуля registry, не зависящая от транспорта.
type Service struct {
	store store.Store
	now   func() time.Time
}

var _ api.Projects = (*Service)(nil)

func newService(st store.Store) *Service {
	return &Service{store: st, now: func() time.Time { return time.Now().UTC() }}
}

// Create создаёт проект.
func (s *Service) Create(ctx context.Context, org, slug, name string) (api.Project, error) {
	var v validationError
	if !slugRe.MatchString(slug) {
		v.fields = append(v.fields, fieldError{"slug", "1–63 символа: строчные латинские буквы, цифры и дефис; без дефиса в начале и в конце"})
	}
	if n := utf8.RuneCountInString(name); n < 1 || n > 100 {
		v.fields = append(v.fields, fieldError{"name", "от 1 до 100 символов"})
	}
	if len(v.fields) > 0 {
		return api.Project{}, &v
	}
	now := s.now()
	p := api.Project{ID: ids.New(idPrefix), Org: org, Slug: slug, Name: name, CreatedAt: now, UpdatedAt: now}
	if err := s.store.CreateProject(ctx, p); err != nil {
		if errors.Is(err, store.ErrSlugTaken) {
			return api.Project{}, errSlugTaken
		}
		return api.Project{}, err
	}
	return p, nil
}

// GetProject реализует api.Projects.
func (s *Service) GetProject(ctx context.Context, id string) (api.Project, error) {
	if !ids.Valid(idPrefix, id) {
		return api.Project{}, api.ErrProjectNotFound
	}
	p, err := s.store.GetProject(ctx, id)
	if errors.Is(err, store.ErrNotFound) {
		return api.Project{}, api.ErrProjectNotFound
	}
	return p, err
}

// page — страница списка.
type page struct {
	items []api.Project
	next  string // пусто на последней странице
}

// List возвращает страницу проектов организации. cursor — непрозрачная строка
// из предыдущей страницы; пустой курсор означает начало списка.
func (s *Service) List(ctx context.Context, org, cursor string, limit int) (page, error) {
	after := ""
	if cursor != "" {
		raw, err := base64.RawURLEncoding.DecodeString(cursor)
		if err != nil || !ids.Valid(idPrefix, string(raw)) {
			return page{}, errBadCursor
		}
		after = string(raw)
	}
	// Запрашиваем на один элемент больше, чтобы узнать, есть ли следующая страница.
	items, err := s.store.ListProjects(ctx, org, after, limit+1)
	if err != nil {
		return page{}, err
	}
	var pg page
	if len(items) > limit {
		items = items[:limit]
		pg.next = base64.RawURLEncoding.EncodeToString([]byte(items[limit-1].ID))
	}
	pg.items = items
	return pg, nil
}
