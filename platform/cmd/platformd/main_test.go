package main

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// Сквозные тесты HTTP-слоя: сгенерированный код, модули, ошибки RFC 9457.

func newTestServer(t *testing.T, modules string) *httptest.Server {
	t.Helper()
	h, _, err := newHandler(modules, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return srv
}

type response struct {
	status int
	header http.Header
	body   map[string]any
}

func do(t *testing.T, srv *httptest.Server, method, path, body string) response {
	t.Helper()
	var rd io.Reader
	if body != "" {
		rd = strings.NewReader(body)
	}
	req, err := http.NewRequest(method, srv.URL+path, rd)
	if err != nil {
		t.Fatal(err)
	}
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	r := response{status: resp.StatusCode, header: resp.Header}
	if len(bytes.TrimSpace(raw)) > 0 {
		if err := json.Unmarshal(raw, &r.body); err != nil {
			t.Fatalf("%s %s: ответ не JSON (%v): %s", method, path, err, raw)
		}
	}
	return r
}

// wantProblem проверяет ответ об ошибке: статус, тип содержимого, код и trace_id.
func wantProblem(t *testing.T, r response, status int, code string) {
	t.Helper()
	if r.status != status {
		t.Errorf("статус %d, ожидался %d; тело: %v", r.status, status, r.body)
	}
	if ct := r.header.Get("Content-Type"); ct != "application/problem+json" {
		t.Errorf("Content-Type %q, ожидался application/problem+json", ct)
	}
	if r.body["code"] != code {
		t.Errorf("code %v, ожидался %q", r.body["code"], code)
	}
	if r.body["trace_id"] == nil || r.body["trace_id"] != r.header.Get("X-Request-Id") {
		t.Errorf("trace_id %v не совпадает с X-Request-Id %q", r.body["trace_id"], r.header.Get("X-Request-Id"))
	}
}

func TestSystemEndpoints(t *testing.T) {
	srv := newTestServer(t, "all")

	if r := do(t, srv, "GET", "/healthz", ""); r.status != 200 || r.body["status"] != "ok" {
		t.Errorf("/healthz: %d %v", r.status, r.body)
	}
	if r := do(t, srv, "GET", "/readyz", ""); r.status != 200 || len(r.body["modules"].([]any)) != 2 {
		t.Errorf("/readyz: %d %v", r.status, r.body)
	}
	r := do(t, srv, "GET", "/v1/capabilities", "")
	if r.status != 200 {
		t.Fatalf("/v1/capabilities: %d %v", r.status, r.body)
	}
	mods, _ := r.body["modules"].([]any)
	if len(mods) != 2 || mods[0].(map[string]any)["name"] != "registry" {
		t.Errorf("modules = %v", r.body["modules"])
	}
}

func TestProjects(t *testing.T) {
	srv := newTestServer(t, "all")

	created := do(t, srv, "POST", "/v1/orgs/acme/projects", `{"slug":"shop","name":"Магазин"}`)
	if created.status != 201 {
		t.Fatalf("создание: %d %v", created.status, created.body)
	}
	id, _ := created.body["id"].(string)
	if !strings.HasPrefix(id, "prj_") {
		t.Fatalf("id = %q", id)
	}

	got := do(t, srv, "GET", "/v1/projects/"+id, "")
	if got.status != 200 || got.body["slug"] != "shop" || got.body["org"] != "acme" {
		t.Errorf("чтение: %d %v", got.status, got.body)
	}

	wantProblem(t, do(t, srv, "POST", "/v1/orgs/acme/projects", `{"slug":"shop","name":"Ещё один"}`), 409, "conflict")
	// В другой организации тот же slug допустим.
	if r := do(t, srv, "POST", "/v1/orgs/other/projects", `{"slug":"shop","name":"Магазин"}`); r.status != 201 {
		t.Errorf("тот же slug в другой организации: %d %v", r.status, r.body)
	}

	inv := do(t, srv, "POST", "/v1/orgs/acme/projects", `{"slug":"Bad Slug","name":""}`)
	wantProblem(t, inv, 422, "validation_failed")
	if errs, _ := inv.body["errors"].([]any); len(errs) != 2 {
		t.Errorf("ожидались ошибки двух полей: %v", inv.body["errors"])
	}

	wantProblem(t, do(t, srv, "POST", "/v1/orgs/acme/projects", `{"slug":`), 400, "invalid_request")
	wantProblem(t, do(t, srv, "GET", "/v1/projects/prj_00000000000000000000000000", ""), 404, "not_found")
	wantProblem(t, do(t, srv, "GET", "/v1/projects/garbage", ""), 404, "not_found")
}

func TestProjectsPagination(t *testing.T) {
	srv := newTestServer(t, "registry")
	for _, slug := range []string{"a", "b", "c", "d", "e"} {
		if r := do(t, srv, "POST", "/v1/orgs/acme/projects", `{"slug":"`+slug+`","name":"`+slug+`"}`); r.status != 201 {
			t.Fatalf("создание %s: %d %v", slug, r.status, r.body)
		}
	}
	var slugs []string
	path := "/v1/orgs/acme/projects?limit=2"
	for range 10 {
		r := do(t, srv, "GET", path, "")
		if r.status != 200 {
			t.Fatalf("список: %d %v", r.status, r.body)
		}
		for _, it := range r.body["items"].([]any) {
			slugs = append(slugs, it.(map[string]any)["slug"].(string))
		}
		next, ok := r.body["next_cursor"].(string)
		if !ok {
			break
		}
		path = "/v1/orgs/acme/projects?limit=2&cursor=" + next
	}
	if strings.Join(slugs, ",") != "a,b,c,d,e" {
		t.Errorf("обход страниц дал %v", slugs)
	}

	wantProblem(t, do(t, srv, "GET", "/v1/orgs/acme/projects?limit=0", ""), 422, "validation_failed")
	wantProblem(t, do(t, srv, "GET", "/v1/orgs/acme/projects?limit=abc", ""), 400, "invalid_request")
	wantProblem(t, do(t, srv, "GET", "/v1/orgs/acme/projects?cursor=@@", ""), 422, "validation_failed")
}

func TestSourcesUseRegistryAPI(t *testing.T) {
	srv := newTestServer(t, "all")

	wantProblem(t, do(t, srv, "POST", "/v1/projects/prj_00000000000000000000000000/sources",
		`{"provider":"git","url":"https://git.example/shop.git"}`), 404, "not_found")

	p := do(t, srv, "POST", "/v1/orgs/acme/projects", `{"slug":"shop","name":"Магазин"}`)
	id := p.body["id"].(string)

	s := do(t, srv, "POST", "/v1/projects/"+id+"/sources", `{"provider":"git","url":"https://git.example/shop.git"}`)
	if s.status != 201 || !strings.HasPrefix(s.body["id"].(string), "src_") || s.body["project_id"] != id {
		t.Fatalf("привязка: %d %v", s.status, s.body)
	}
	wantProblem(t, do(t, srv, "POST", "/v1/projects/"+id+"/sources", `{"provider":"svn","url":"x"}`), 422, "validation_failed")

	l := do(t, srv, "GET", "/v1/projects/"+id+"/sources", "")
	if l.status != 200 || len(l.body["items"].([]any)) != 1 {
		t.Errorf("список источников: %d %v", l.status, l.body)
	}
}

func TestRouteErrors(t *testing.T) {
	srv := newTestServer(t, "all")
	wantProblem(t, do(t, srv, "GET", "/v1/nothing-here", ""), 404, "route_not_found")
	r := do(t, srv, "DELETE", "/v1/capabilities", "")
	wantProblem(t, r, 405, "method_not_allowed")
	if r.header.Get("Allow") == "" {
		t.Error("в ответе 405 нет заголовка Allow")
	}
}

func TestRequestID(t *testing.T) {
	srv := newTestServer(t, "registry")
	req, _ := http.NewRequest("GET", srv.URL+"/healthz", nil)
	req.Header.Set("X-Request-Id", "client-supplied-42")
	resp, err := srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if got := resp.Header.Get("X-Request-Id"); got != "client-supplied-42" {
		t.Errorf("X-Request-Id = %q, ожидался идентификатор клиента", got)
	}
}

func TestModuleSelection(t *testing.T) {
	if _, err := buildModules("source"); err == nil {
		t.Error("source без registry должен давать ошибку")
	}
	if _, err := buildModules("billing"); err == nil {
		t.Error("неизвестный модуль должен давать ошибку")
	}
	srv := newTestServer(t, "registry")
	wantProblem(t, do(t, srv, "GET", "/v1/projects/prj_00000000000000000000000000/sources", ""), 404, "route_not_found")
}
