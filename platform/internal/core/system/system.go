// Package system реализует служебные конечные точки ядра:
// /healthz, /readyz и /v1/capabilities (api/openapi/core.yaml).
package system

import (
	"context"
	"net/http"
	"time"

	"platform.example/platform/internal/core/httpapi"
	"platform.example/platform/internal/core/module"
	"platform.example/platform/internal/version"
)

// readyTimeout ограничивает проверку готовности одного модуля.
const readyTimeout = 2 * time.Second

// Service отвечает на служебные запросы.
type Service struct {
	modules []module.Module
}

var _ httpapi.StrictServerInterface = (*Service)(nil)

// New возвращает Service для включённых модулей.
func New(modules []module.Module) *Service {
	return &Service{modules: modules}
}

// RegisterRoutes регистрирует служебные маршруты.
func (s *Service) RegisterRoutes(mux *http.ServeMux, eh module.ErrorHandlers) {
	strict := httpapi.NewStrictHandlerWithOptions(s, nil, httpapi.StrictHTTPServerOptions{
		RequestErrorHandlerFunc:  eh.Request,
		ResponseErrorHandlerFunc: eh.Response,
	})
	httpapi.HandlerWithOptions(strict, httpapi.StdHTTPServerOptions{
		BaseRouter:       mux,
		ErrorHandlerFunc: eh.Request,
	})
}

// GetHealth сообщает, что процесс жив. Модули не опрашиваются:
// для этого есть /readyz.
func (s *Service) GetHealth(ctx context.Context, _ httpapi.GetHealthRequestObject) (httpapi.GetHealthResponseObject, error) {
	return httpapi.GetHealth200JSONResponse{
		Status:  httpapi.HealthStatus("ok"),
		Modules: []httpapi.ModuleHealth{},
	}, nil
}

// GetReadiness опрашивает все включённые модули.
func (s *Service) GetReadiness(ctx context.Context, _ httpapi.GetReadinessRequestObject) (httpapi.GetReadinessResponseObject, error) {
	h := httpapi.Health{Status: httpapi.HealthStatus("ok"), Modules: make([]httpapi.ModuleHealth, 0, len(s.modules))}
	for _, m := range s.modules {
		mh := httpapi.ModuleHealth{Name: m.Name(), Status: httpapi.ModuleHealthStatus("ok")}
		cctx, cancel := context.WithTimeout(ctx, readyTimeout)
		err := m.Ready(cctx)
		cancel()
		if err != nil {
			detail := err.Error()
			mh.Status = httpapi.ModuleHealthStatus("unavailable")
			mh.Detail = &detail
			h.Status = httpapi.HealthStatus("unavailable")
		}
		h.Modules = append(h.Modules, mh)
	}
	if h.Status != httpapi.HealthStatus("ok") {
		return httpapi.GetReadiness503JSONResponse(h), nil
	}
	return httpapi.GetReadiness200JSONResponse(h), nil
}

// GetCapabilities сообщает версию и включённые модули.
func (s *Service) GetCapabilities(ctx context.Context, _ httpapi.GetCapabilitiesRequestObject) (httpapi.GetCapabilitiesResponseObject, error) {
	ver, commit := version.Info()
	c := httpapi.Capabilities{Version: ver, Modules: make([]httpapi.ModuleInfo, 0, len(s.modules))}
	if commit != "" {
		c.Commit = &commit
	}
	for _, m := range s.modules {
		c.Modules = append(c.Modules, httpapi.ModuleInfo{Name: m.Name(), ApiVersion: m.APIVersion()})
	}
	return httpapi.GetCapabilities200JSONResponse(c), nil
}
