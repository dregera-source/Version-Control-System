// Package registry — модуль Project Registry (документ 03, раздел 1).
//
// Заглушка каркаса: создание, чтение и список проектов, хранение в памяти.
// Пакет api — единственная часть модуля, доступная другим модулям.
package registry

import (
	"context"
	"errors"
	"net/http"

	"platform.example/platform/internal/core/apitypes"
	"platform.example/platform/internal/core/module"
	"platform.example/platform/internal/core/problem"
	"platform.example/platform/internal/registry/api"
	"platform.example/platform/internal/registry/httpapi"
	"platform.example/platform/internal/registry/store"
)

const (
	defaultLimit = 50
	maxLimit     = 200
)

// Module — модуль registry.
type Module struct {
	svc *Service
}

var _ module.Module = (*Module)(nil)

// New возвращает модуль, работающий с хранилищем st.
func New(st store.Store) *Module {
	return &Module{svc: newService(st)}
}

func (m *Module) Name() string                    { return "registry" }
func (m *Module) APIVersion() string              { return "v1" }
func (m *Module) Ready(ctx context.Context) error { return nil }

// Projects возвращает интерфейс для других модулей.
func (m *Module) Projects() api.Projects { return m.svc }

// RegisterRoutes регистрирует маршруты из api/openapi/registry.yaml.
func (m *Module) RegisterRoutes(mux *http.ServeMux, eh module.ErrorHandlers) {
	strict := httpapi.NewStrictHandlerWithOptions(handlers{m.svc}, nil, httpapi.StrictHTTPServerOptions{
		RequestErrorHandlerFunc:  eh.Request,
		ResponseErrorHandlerFunc: eh.Response,
	})
	httpapi.HandlerWithOptions(strict, httpapi.StdHTTPServerOptions{
		BaseRouter:       mux,
		ErrorHandlerFunc: eh.Request,
	})
}

// handlers переводит HTTP-запросы в вызовы Service.
type handlers struct{ svc *Service }

var _ httpapi.StrictServerInterface = handlers{}

func (h handlers) ListProjects(ctx context.Context, req httpapi.ListProjectsRequestObject) (httpapi.ListProjectsResponseObject, error) {
	limit := defaultLimit
	if req.Params.Limit != nil {
		limit = *req.Params.Limit
	}
	if limit < 1 || limit > maxLimit {
		return listProblem(problem.Invalid(ctx, problem.Field("limit", "от 1 до 200"))), nil
	}
	cursor := ""
	if req.Params.Cursor != nil {
		cursor = *req.Params.Cursor
	}
	pg, err := h.svc.List(ctx, req.Org, cursor, limit)
	if errors.Is(err, errBadCursor) {
		return listProblem(problem.Invalid(ctx, problem.Field("cursor", "курсор не распознан; начните список заново без cursor"))), nil
	}
	if err != nil {
		return nil, err
	}
	out := httpapi.ListProjects200JSONResponse{Items: make([]httpapi.Project, 0, len(pg.items))}
	for _, p := range pg.items {
		out.Items = append(out.Items, toHTTP(p))
	}
	if pg.next != "" {
		out.NextCursor = &pg.next
	}
	return out, nil
}

func (h handlers) CreateProject(ctx context.Context, req httpapi.CreateProjectRequestObject) (httpapi.CreateProjectResponseObject, error) {
	if req.Body == nil {
		return createProblem(problem.BadRequest(ctx, "тело запроса обязательно")), nil
	}
	p, err := h.svc.Create(ctx, req.Org, req.Body.Slug, req.Body.Name)
	var verr *validationError
	switch {
	case errors.As(err, &verr):
		return createProblem(problem.Invalid(ctx, fieldErrors(verr)...)), nil
	case errors.Is(err, errSlugTaken):
		return createProblem(problem.Conflict(ctx,
			"в организации "+req.Org+" уже есть проект "+req.Body.Slug,
			"Выберите другой slug или получите существующий проект через GET /v1/orgs/{org}/projects.")), nil
	case err != nil:
		return nil, err
	}
	return httpapi.CreateProject201JSONResponse(toHTTP(p)), nil
}

func (h handlers) GetProject(ctx context.Context, req httpapi.GetProjectRequestObject) (httpapi.GetProjectResponseObject, error) {
	p, err := h.svc.GetProject(ctx, req.ProjectId)
	if errors.Is(err, api.ErrProjectNotFound) {
		return getProblem(problem.NotFound(ctx, "проект "+req.ProjectId+" не найден")), nil
	}
	if err != nil {
		return nil, err
	}
	return httpapi.GetProject200JSONResponse(toHTTP(p)), nil
}

func toHTTP(p api.Project) httpapi.Project {
	return httpapi.Project{
		Id:        p.ID,
		Org:       p.Org,
		Slug:      p.Slug,
		Name:      p.Name,
		CreatedAt: p.CreatedAt,
		UpdatedAt: p.UpdatedAt,
	}
}

func fieldErrors(v *validationError) []apitypes.FieldError {
	out := make([]apitypes.FieldError, 0, len(v.fields))
	for _, f := range v.fields {
		out = append(out, problem.Field(f.field, f.message))
	}
	return out
}

// Сгенерированный код заводит отдельный тип ответа об ошибке для каждой операции.

func listProblem(p apitypes.Problem) httpapi.ListProjectsdefaultApplicationProblemPlusJSONResponse {
	return httpapi.ListProjectsdefaultApplicationProblemPlusJSONResponse{Body: p, StatusCode: p.Status}
}

func createProblem(p apitypes.Problem) httpapi.CreateProjectdefaultApplicationProblemPlusJSONResponse {
	return httpapi.CreateProjectdefaultApplicationProblemPlusJSONResponse{Body: p, StatusCode: p.Status}
}

func getProblem(p apitypes.Problem) httpapi.GetProjectdefaultApplicationProblemPlusJSONResponse {
	return httpapi.GetProjectdefaultApplicationProblemPlusJSONResponse{Body: p, StatusCode: p.Status}
}
