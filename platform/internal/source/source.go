// Package source — модуль Source Provider (документ 03, раздел 2).
//
// Заглушка каркаса: привязка источника кода к проекту. Существование проекта
// проверяется через registry/api — это пример разрешённой связи между модулями.
// Порт SourceProvider и его адаптеры появятся в срезе 5 этапа 1.
package source

import (
	"context"
	"errors"
	"net/http"
	"time"

	"platform.example/platform/internal/core/apitypes"
	"platform.example/platform/internal/core/ids"
	"platform.example/platform/internal/core/module"
	"platform.example/platform/internal/core/problem"
	registryapi "platform.example/platform/internal/registry/api"
	"platform.example/platform/internal/source/httpapi"
	"platform.example/platform/internal/source/store"
)

// Module — модуль source.
type Module struct {
	store    store.Store
	projects registryapi.Projects
	now      func() time.Time
}

var _ module.Module = (*Module)(nil)

// New возвращает модуль. projects — доступ к проектам модуля registry.
func New(st store.Store, projects registryapi.Projects) *Module {
	return &Module{store: st, projects: projects, now: func() time.Time { return time.Now().UTC() }}
}

func (m *Module) Name() string                    { return "source" }
func (m *Module) APIVersion() string              { return "v1" }
func (m *Module) Ready(ctx context.Context) error { return nil }

// RegisterRoutes регистрирует маршруты из api/openapi/source.yaml.
func (m *Module) RegisterRoutes(mux *http.ServeMux, eh module.ErrorHandlers) {
	strict := httpapi.NewStrictHandlerWithOptions(m, nil, httpapi.StrictHTTPServerOptions{
		RequestErrorHandlerFunc:  eh.Request,
		ResponseErrorHandlerFunc: eh.Response,
	})
	httpapi.HandlerWithOptions(strict, httpapi.StdHTTPServerOptions{
		BaseRouter:       mux,
		ErrorHandlerFunc: eh.Request,
	})
}

var _ httpapi.StrictServerInterface = (*Module)(nil)

func (m *Module) ListSources(ctx context.Context, req httpapi.ListSourcesRequestObject) (httpapi.ListSourcesResponseObject, error) {
	notFound, err := m.checkProject(ctx, req.ProjectId)
	if err != nil {
		return nil, err
	}
	if notFound != nil {
		return httpapi.ListSourcesdefaultApplicationProblemPlusJSONResponse{Body: *notFound, StatusCode: notFound.Status}, nil
	}
	bs, err := m.store.ListBindings(ctx, req.ProjectId)
	if err != nil {
		return nil, err
	}
	out := httpapi.ListSources200JSONResponse{Items: make([]httpapi.Source, 0, len(bs))}
	for _, b := range bs {
		out.Items = append(out.Items, toHTTP(b))
	}
	return out, nil
}

func (m *Module) CreateSource(ctx context.Context, req httpapi.CreateSourceRequestObject) (httpapi.CreateSourceResponseObject, error) {
	fail := func(p apitypes.Problem) httpapi.CreateSourcedefaultApplicationProblemPlusJSONResponse {
		return httpapi.CreateSourcedefaultApplicationProblemPlusJSONResponse{Body: p, StatusCode: p.Status}
	}
	if req.Body == nil {
		return fail(problem.BadRequest(ctx, "тело запроса обязательно")), nil
	}
	notFound, err := m.checkProject(ctx, req.ProjectId)
	if err != nil {
		return nil, err
	}
	if notFound != nil {
		return fail(*notFound), nil
	}
	var fields []apitypes.FieldError
	switch provider := string(req.Body.Provider); provider {
	case "git", "archive", "forgejo":
	default:
		fields = append(fields, problem.Field("provider", "одно из: git, archive, forgejo"))
	}
	if n := len(req.Body.Url); n < 1 || n > 2048 {
		fields = append(fields, problem.Field("url", "от 1 до 2048 символов"))
	}
	if len(fields) > 0 {
		return fail(problem.Invalid(ctx, fields...)), nil
	}
	b := store.Binding{
		ID:        ids.New("src"),
		ProjectID: req.ProjectId,
		Provider:  string(req.Body.Provider),
		URL:       req.Body.Url,
		CreatedAt: m.now(),
	}
	if err := m.store.CreateBinding(ctx, b); err != nil {
		return nil, err
	}
	return httpapi.CreateSource201JSONResponse(toHTTP(b)), nil
}

// checkProject возвращает ответ 404, если проекта нет; nil, nil — если проект есть;
// error — если registry ответил непредвиденной ошибкой.
func (m *Module) checkProject(ctx context.Context, id string) (*apitypes.Problem, error) {
	_, err := m.projects.GetProject(ctx, id)
	if errors.Is(err, registryapi.ErrProjectNotFound) {
		p := problem.NotFound(ctx, "проект "+id+" не найден")
		return &p, nil
	}
	return nil, err
}

func toHTTP(b store.Binding) httpapi.Source {
	return httpapi.Source{
		Id:        b.ID,
		ProjectId: b.ProjectID,
		Provider:  httpapi.SourceProvider(b.Provider),
		Url:       b.URL,
		CreatedAt: b.CreatedAt,
	}
}
